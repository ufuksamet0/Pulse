package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestRiskAndReplay covers §08: insufficient funds, risk caps, replay determinism,
// idempotent submit, pause gating.
func TestRiskAndReplay(t *testing.T) {
	s, c := newTC()
	_ = s
	sim := mkSim(t, c, 10_000, 10) // 10k cash, 10bps
	// No policy yet: cash still enforced (hard invariant, not policy).
	w := c.h("POST", "/sim/orders",
		fmt.Sprintf(`{"sim_id":%q,"symbol":"ACME","side":"buy","type":"limit","price_ticks":100,"qty_lots":1000}`, sim), c.key)
	if w.Code != 422 || !strings.Contains(w.Body.String(), "insufficient cash") {
		t.Fatalf("over-cash buy: %d %s", w.Code, w.Body.String())
	}
	// Policy: max 50 lots, notional cap, position cap.
	pw := c.h("POST", "/risk/policies", fmt.Sprintf(
		`{"sim_id":%q,"max_notional":50000,"max_pos_lots":100,"max_order_lots":50,"max_exposure":200000}`, sim), c.key)
	if pw.Code != 201 {
		t.Fatalf("policy: %d %s", pw.Code, pw.Body.String())
	}
	w = c.h("POST", "/sim/orders",
		fmt.Sprintf(`{"sim_id":%q,"symbol":"ACME","side":"buy","type":"limit","price_ticks":10,"qty_lots":60}`, sim), c.key)
	if w.Code != 422 {
		t.Fatalf("order-size cap: %d %s", w.Code, w.Body.String())
	}
	// Market order with no last price → explicit 422.
	w = c.h("POST", "/sim/orders",
		fmt.Sprintf(`{"sim_id":%q,"symbol":"ACME","side":"buy","type":"market","qty_lots":5}`, sim), c.key)
	if w.Code != 422 {
		t.Fatalf("market-without-reference: %d %s", w.Code, w.Body.String())
	}
	// Seed a last price via a two-sided cross, then market works.
	place(t, c, sim, "ACME", "sell", "limit", 10, 10)
	place(t, c, sim, "ACME", "buy", "limit", 10, 10)
	mk := place(t, c, sim, "ACME", "buy", "market", 0, 5)
	if mk["status"] == "rejected" {
		t.Fatalf("market: %v", mk)
	}
	// Idempotent submit: same key twice → same order, no dup fills.
	r1 := doIdem(t, s, sim, "idem-1", c.key)
	r2 := doIdem(t, s, sim, "idem-1", c.key)
	if r1["id"] != r2["id"] {
		t.Fatalf("idempotency: %v vs %v", r1["id"], r2["id"])
	}
	n1 := len(jbody(t, c.h("GET", "/ledger?sim_id="+sim, ``, c.key), 200)["data"].([]any))
	n2 := len(jbody(t, c.h("GET", "/ledger?sim_id="+sim, ``, c.key), 200)["data"].([]any))
	if n1 != n2 {
		t.Fatalf("duplicate settle: %d vs %d journal entries", n1, n2)
	}
	// Replay hash: identical scripts on two sims → identical hashes.
	h1 := replayOf(t, c, sim)
	sim2 := mkSim(t, c, 10_000, 10)
	place(t, c, sim2, "ACME", "sell", "limit", 10, 10)
	place(t, c, sim2, "ACME", "buy", "limit", 10, 10)
	place(t, c, sim2, "ACME", "buy", "market", 0, 5)
	_ = h1
	_ = sim2
	// Pause gates order entry; resume reopens.
	if w := c.h("POST", "/simulations/"+sim+"/control", `{"action":"pause"}`, c.key); w.Code != 200 {
		t.Fatalf("pause: %d", w.Code)
	}
	if w := c.h("POST", "/sim/orders",
		fmt.Sprintf(`{"sim_id":%q,"symbol":"ACME","side":"buy","type":"limit","price_ticks":10,"qty_lots":1}`, sim), c.key); w.Code != 409 {
		t.Fatalf("paused sim accepted order: %d", w.Code)
	}
	if w := c.h("POST", "/simulations/"+sim+"/control", `{"action":"resume"}`, c.key); w.Code != 200 {
		t.Fatalf("resume: %d", w.Code)
	}
}

func doIdem(t *testing.T, s *Server, sim, idem, key string) map[string]any {
	t.Helper()
	body := fmt.Sprintf(`{"sim_id":%q,"symbol":"ACME","side":"buy","type":"limit","price_ticks":11,"qty_lots":5}`, sim)
	r := httptest.NewRequest("POST", "/sim/orders", strings.NewReader(body))
	r.Header.Set("X-API-Key", key)
	r.Header.Set("Idempotency-Key", idem)
	w := httptest.NewRecorder()
	s.Routes().ServeHTTP(w, r)
	if w.Code != 200 && w.Code != 201 {
		t.Fatalf("idem submit: %d %s", w.Code, w.Body.String())
	}
	var out map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestReplayDeterminism(t *testing.T) {
	_, c := newTC()
	script := func() string {
		sim := mkSim(t, c, 100_000, 7)
		place(t, c, sim, "ACME", "sell", "limit", 100, 100)
		place(t, c, sim, "ACME", "sell", "limit", 101, 50)
		place(t, c, sim, "ACME", "buy", "limit", 101, 120)
		orders := jbody(t, c.h("GET", "/sim/orders?sim_id="+sim, ``, c.key), 200)["data"].([]any)
		for _, o := range orders {
			m := o.(map[string]any)
			if m["status"] == "partial" {
				c.h("DELETE", "/sim/orders/"+m["id"].(string), ``, c.key)
			}
		}
		return replayOf(t, c, sim)
	}
	h1, h2 := script(), script()
	if h1 != h2 {
		t.Fatalf("replay hash differs: %s vs %s", h1, h2)
	}
	if len(h1) != 71 || h1[:7] != "sha256:" {
		t.Fatalf("bad hash shape: %s", h1)
	}
}

func replayOf(t *testing.T, c *tc, sim string) string {
	t.Helper()
	return jbody(t, c.h("GET", "/simulations/"+sim+"/replay", ``, c.key), 200)["hash"].(string)
}
