// Package store: in-memory live store (+ PG write-through in Phase 3).
package store

import (
	"sync"
	"time"
)

// APIKey is a hashed credential record (raw values never persisted).
type APIKey struct {
	ID        string    `json:"id"`
	Prefix    string    `json:"prefix"`
	KeyHash   string    `json:"-"`
	Role      string    `json:"role"`
	Scopes    []string  `json:"scopes"`
	Revoked   bool      `json:"revoked"`
	CreatedAt time.Time `json:"created_at"`
}

// Memory is the process-local live store. PG mirrors it when configured.
type Memory struct {
	Mu    sync.RWMutex
	Keys  []APIKey
	Audit []string
}

// NewMemory returns an empty store.
func NewMemory() *Memory { return &Memory{} }

// Log appends an audit line.
func (m *Memory) Log(actor, action, ref string) {
	m.Mu.Lock()
	defer m.Mu.Unlock()
	m.Audit = append(m.Audit, time.Now().UTC().Format(time.RFC3339)+" "+actor+" "+action+" "+ref)
}
