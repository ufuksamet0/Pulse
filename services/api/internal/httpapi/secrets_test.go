package httpapi

import (
	"strings"
	"testing"
)

// TestSecretsNeverLeak guards hashes, audit, and error paths.
func TestSecretsNeverLeak(t *testing.T) {
	s, c := newTC()
	_ = s
	raw := c.key
	w := c.h("GET", "/keys", ``, raw)
	body := w.Body.String()
	if strings.Contains(body, "key_hash") || strings.Contains(body, raw) {
		t.Fatalf("key material in listing: %s", body)
	}
	for _, line := range s.Store.Audit {
		if strings.Contains(line, raw) {
			t.Fatalf("raw key in audit: %s", line)
		}
	}
	w = c.h("GET", "/models", ``, "pu_" + strings.Repeat("0", 48))
	if w.Code != 401 || strings.Contains(w.Body.String(), "pu_0000") {
		t.Fatalf("bad key echo: %d %s", w.Code, w.Body.String())
	}
}
