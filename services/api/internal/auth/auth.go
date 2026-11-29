// Package auth: API keys + roles. Hashed at rest, reveal-once, bootstrap owner.
package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"time"

	"pulse/api/internal/store"
)

// Scopes per role.
var Roles = map[string][]string{
	"owner":  {"manage", "write", "read"},
	"admin":  {"manage", "write", "read"},
	"member": {"write", "read"},
	"viewer": {"read"},
}

// Hash binds the raw key with a domain separator.
func Hash(raw string) string {
	sum := sha256.Sum256([]byte("pulse-key:" + raw))
	return hex.EncodeToString(sum[:])
}

// NewRaw mints a reveal-once key.
func NewRaw() string {
	var b [24]byte
	_, _ = rand.Read(b[:])
	return "pu_" + hex.EncodeToString(b[:])
}

// BootstrapOwner creates the first owner key iff none exists.
func BootstrapOwner(s *store.Memory) (store.APIKey, string, bool) {
	s.Mu.RLock()
	n := len(s.Keys)
	s.Mu.RUnlock()
	if n > 0 {
		return store.APIKey{}, "", false
	}
	raw := NewRaw()
	k := store.APIKey{ID: "key_" + raw[3:9], Prefix: raw[:9], KeyHash: Hash(raw),
		Role: "owner", Scopes: Roles["owner"], CreatedAt: time.Now().UTC()}
	s.Mu.Lock()
	s.Keys = append(s.Keys, k)
	s.Mu.Unlock()
	return k, raw, true
}

// Lookup verifies a raw key against stored hashes.
func Lookup(s *store.Memory, raw string) (store.APIKey, bool) {
	s.Mu.RLock()
	defer s.Mu.RUnlock()
	for _, k := range s.Keys {
		if k.Revoked {
			continue
		}
		if subtle.ConstantTimeCompare([]byte(Hash(raw)), []byte(k.KeyHash)) == 1 {
			return k, true
		}
	}
	return store.APIKey{}, false
}

// Allows reports scope membership.
func Allows(k store.APIKey, scope string) bool {
	for _, s := range k.Scopes {
		if s == scope {
			return true
		}
	}
	return false
}
