package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"pulse/api/internal/config"
	"pulse/api/internal/store"
)

type tc struct {
	h   func(method, path, body, key string) *httptest.ResponseRecorder
	key string
}

func newTC() (*Server, *tc) {
	s := New(config.Config{Addr: ":0", RateLimitRPM: 10000, BodyLimitBytes: 4 << 20}, store.NewMemory())
	h := s.Routes()
	do := func(method, path, body, key string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		if key != "" {
			r.Header.Set("X-API-Key", key)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	w := do("POST", "/keys", `{}`, "")
	if w.Code != 201 {
		panic("bootstrap: " + w.Body.String())
	}
	var owner string
	for _, p := range strings.Split(w.Body.String(), `"`) {
		if strings.HasPrefix(p, "pu_") && len(p) > 12 {
			owner = p
			break
		}
	}
	return s, &tc{do, owner}
}

func jbody(t *testing.T, w *httptest.ResponseRecorder, want int) map[string]any {
	t.Helper()
	if w.Code != want {
		t.Fatalf("want %d got %d: %s", want, w.Code, w.Body.String())
	}
	var out map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v (%s)", err, w.Body.String())
	}
	return out
}

func mkSim(t *testing.T, c *tc, cash, fee int64) string {
	t.Helper()
	w := c.h("POST", "/simulations", fmt.Sprintf(`{"cash":%d,"fee_bps":%d,"seed":42}`, cash, fee), c.key)
	return jbody(t, w, 201)["id"].(string)
}

func place(t *testing.T, c *tc, sim, sym, side, typ string, price, qty int64) map[string]any {
	t.Helper()
	body := fmt.Sprintf(`{"sim_id":%q,"symbol":%q,"side":%q,"type":%q,"price_ticks":%d,"qty_lots":%d}`,
		sim, sym, side, typ, price, qty)
	return jbody(t, c.h("POST", "/sim/orders", body, c.key), 201)
}

// TestSliceE2E is the vertical slice: two makers + taker, fills, ledger, portfolio.
func TestSliceE2E(t *testing.T) {
	_, c := newTC()
	sim := mkSim(t, c, 1_000_000, 0)
	// Maker asks: 100 @10, then 50 @11.
	place(t, c, sim, "ACME", "sell", "limit", 10, 100)
	place(t, c, sim, "ACME", "sell", "limit", 11, 50)
	// Taker buys 120 @11: fills 100@10 + 20@11, partial.
	tk := place(t, c, sim, "ACME", "buy", "limit", 11, 120)
	if tk["filled"].(float64) != 120 || tk["status"] != "filled" {
		t.Fatalf("taker: %v", tk)
	}
	// Partial conservation: makers filled 100 and 20, resting 30 @11.
	orders := jbody(t, c.h("GET", "/sim/orders?sim_id="+sim, ``, c.key), 200)["data"].([]any)
	var resting float64
	for _, o := range orders {
		m := o.(map[string]any)
		if m["status"] == "partial" {
			resting += m["qty_lots"].(float64) - m["filled"].(float64)
		}
	}
	if resting != 30 {
		t.Fatalf("resting = %v, want 30", resting)
	}
	// Ledger balances and portfolio reconciles: cash 1e6 - (100*10+20*11) = 998780.
	led := jbody(t, c.h("GET", "/ledger?sim_id="+sim, ``, c.key), 200)
	if !led["balanced"].(bool) {
		t.Fatalf("journal unbalanced: %v", led)
	}
	pf := jbody(t, c.h("GET", "/portfolio?sim_id="+sim, ``, c.key), 200)
	if int(pf["cash"].(float64)) != 1_000_000-1220 {
		t.Fatalf("cash = %v", pf["cash"])
	}
	if int(pf["equity"].(float64)) != 1_000_000-1220+120*11 {
		t.Fatalf("equity = %v (last=11)", pf["equity"])
	}
	// Cancel the resting remainder.
	var partialID string
	for _, o := range orders {
		m := o.(map[string]any)
		if m["status"] == "partial" {
			partialID = m["id"].(string)
		}
	}
	if got := jbody(t, c.h("DELETE", "/sim/orders/"+partialID, ``, c.key), 200)["status"]; got != "cancelled" {
		t.Fatalf("cancel: %v", got)
	}
	if w := c.h("DELETE", "/sim/orders/"+partialID, ``, c.key); w.Code != 409 {
		t.Fatalf("double cancel: %d", w.Code)
	}
}
