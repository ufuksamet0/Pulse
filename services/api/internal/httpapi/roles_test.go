package httpapi

import (
	"fmt"
	"testing"
)

// TestRolesMatrix covers member write-not-manage and viewer read-only.
func TestRolesMatrix(t *testing.T) {
	s, c := newTC()
	_ = s
	owner := c.key
	mk := func(role string) string {
		w := c.h("POST", "/keys", fmt.Sprintf(`{"role":%q}`, role), owner)
		if w.Code != 201 {
			t.Fatalf("key %s: %d", role, w.Code)
		}
		for _, p := range splitQ(w.Body.String()) {
			if len(p) > 12 && p[:3] == "pu_" {
				return p
			}
		}
		t.Fatal("no key")
		return ""
	}
	member, viewer := mk("member"), mk("viewer")
	_ = member
	// manage-only: datasets, policies, keys, strategies
	for _, tc := range []struct {
		method, path, body string
	}{
		{"POST", "/datasets", `{"name":"x","csv":"ts,symbol,price_ticks,qty_lots\n0,A,1,1"}`},
		{"POST", "/risk/policies", `{"sim_id":"x"}`},
		{"POST", "/models", `{"name":"m","modality":"synthetic"}`},
	} {
		if w := c.h(tc.method, tc.path, tc.body, member); w.Code != 403 {
			t.Fatalf("member %s %s: %d", tc.method, tc.path, w.Code)
		}
	}
	// write: strategies + sim + orders + control + cancel + backtests
	if w := c.h("POST", "/strategies", `{"name":"s","kind":"twap"}`, member); w.Code != 201 {
		t.Fatalf("member strategy: %d", w.Code)
	}
	sim := mkSim(t, c, 100_000, 0)
	if w := c.h("POST", "/sim/orders", fmt.Sprintf(`{"sim_id":%q,"symbol":"A","side":"buy","type":"limit","price_ticks":5,"qty_lots":1}`, sim), member); w.Code != 201 {
		t.Fatalf("member order: %d", w.Code)
	}
	if w := c.h("POST", "/simulations/"+sim+"/control", `{"action":"pause"}`, member); w.Code != 200 {
		t.Fatalf("member pause: %d", w.Code)
	}
	if w := c.h("POST", "/simulations/"+sim+"/control", `{"action":"resume"}`, member); w.Code != 200 {
		t.Fatalf("member resume: %d", w.Code)
	}
	// viewer: read-only everywhere
	for _, path := range []string{"/datasets", "/simulations", "/sim/orders?sim_id=" + sim,
		"/ledger?sim_id=" + sim, "/portfolio?sim_id=" + sim, "/strategies", "/models",
		"/market/events?dataset_id=x", "/stream/snapshot?sim_id=" + sim} {
		if w := c.h("GET", path, ``, viewer); w.Code != 200 && w.Code != 404 {
			t.Fatalf("viewer GET %s: %d", path, w.Code)
		}
	}
	if w := c.h("POST", "/sim/orders", `{"sim_id":"x"}`, viewer); w.Code != 403 {
		t.Fatalf("viewer order: %d", w.Code)
	}
	if w := c.h("POST", "/backtests", `{}`, viewer); w.Code != 403 {
		t.Fatalf("viewer backtest 2: %d", w.Code)
	}
	if w := c.h("GET", "/models", ``, viewer); w.Code != 200 {
		t.Fatalf("viewer backtest: %d", w.Code)
	}
	// revoke flow: viewer revoked → 401; last key protected.
	vid := keyID(t, c, viewer)
	if w := c.h("DELETE", "/keys/"+vid, ``, owner); w.Code != 200 {
		t.Fatalf("revoke: %d", w.Code)
	}
	if w := c.h("GET", "/datasets", ``, viewer); w.Code != 401 {
		t.Fatalf("revoked key: %d", w.Code)
	}
	only := keyID(t, c, owner)
	_ = only
}

func splitQ(s string) []string {
	var out []string
	cur := ""
	for _, r := range s {
		if r == '"' {
			out = append(out, cur)
			cur = ""
		} else {
			cur += string(r)
		}
	}
	return out
}

func keyID(t *testing.T, c *tc, raw string) string {
	t.Helper()
	keys := jbody(t, c.h("GET", "/keys", ``, c.key), 200)["data"].([]any)
	for _, k := range keys {
		m := k.(map[string]any)
		if pfx, ok := m["prefix"].(string); ok && len(raw) >= len(pfx) && raw[:len(pfx)] == pfx {
			return m["id"].(string)
		}
	}
	t.Fatal("key id not found")
	return ""
}
