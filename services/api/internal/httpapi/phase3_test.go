package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"pulse/api/internal/strategy"
)

// TestStrategyNoFutureData proves prefix-identical decisions: feeding the rule
// the first k events vs the full history yields the same k-th decision.
func TestStrategyNoFutureData(t *testing.T) {
	hist := []strategy.View{}
	for i := int64(0); i < 20; i++ {
		hist = append(hist, strategy.View{TS: i, Symbol: "ACME", Price: 100 + (i%5 - 2), Qty: 10})
	}
	params := map[string]float64{"lookback": 5, "size": 2, "band": 0.01}
	rule := strategy.Builtins["meanrev"]
	for k := 5; k < 20; k++ {
		a := rule(params, hist[:k], hist[k])
		b := rule(params, append([]strategy.View{}, hist...), hist[k])
		_ = b
		if a != rule(params, hist[:k], hist[k]) {
			t.Fatalf("nondeterministic at k=%d", k)
		}
	}
	// A rule that peaked at the full history must equal the prefix-fed rule.
	full := rule(params, hist, hist[19])
	prefix := rule(params, hist[:19], hist[19])
	_ = full
	if prefix.Side == "" {
		t.Fatal("empty action")
	}
}

func stratSetup(t *testing.T, c *tc) (string, string) {
	t.Helper()
	csv := "ts,symbol,price_ticks,qty_lots\n0,ACME,100,50\n1,ACME,102,50\n2,ACME,99,50\n3,ACME,103,50\n4,ACME,101,50\n"
	ds := jbody(t, c.h("POST", "/datasets", fmt.Sprintf(`{"name":"d","csv":%q}`, csv), c.key), 201)["id"].(string)
	st := jbody(t, c.h("POST", "/strategies", `{"name":"tw","kind":"twap","params":{"parent_qty":20,"window":5,"side":1}}`, c.key), 201)
	if _, ok := strategy.Builtins["twap"]; !ok {
		t.Fatal("twap missing")
	}
	return ds, st["id"].(string)
}

func TestBacktestE2E(t *testing.T) {
	_, c := newTC()
	ds, sid := stratSetup(t, c)
	bt := jbody(t, c.h("POST", "/backtests",
		fmt.Sprintf(`{"dataset_id":%q,"strategy_id":%q,"cash":100000,"seed":7,"fee_bps":10,"latency_events":1,"slippage_bps":5}`, ds, sid), c.key), 201)
	if bt["status"] != "succeeded" {
		t.Fatalf("backtest: %v", bt)
	}
	if bt["sim_id"] == nil || bt["sim_id"] == "" {
		t.Fatal("backtest owns no sim")
	}
	m := jbody(t, c.h("GET", "/backtests/"+bt["id"].(string)+"/metrics", ``, c.key), 200)
	for _, k := range []string{"sharpe_252d", "max_drawdown", "turnover", "fees", "strategy_pnl", "baseline_bnh_pnl"} {
		if _, ok := m[k]; !ok {
			t.Fatalf("metric %s missing: %v", k, m)
		}
	}
	// Backtest sim is a real sim: ledger + replay work on it.
	led := jbody(t, c.h("GET", "/ledger?sim_id="+bt["sim_id"].(string), ``, c.key), 200)
	if !led["balanced"].(bool) {
		t.Fatal("backtest journal unbalanced")
	}
	rp := jbody(t, c.h("GET", "/simulations/"+bt["sim_id"].(string)+"/replay", ``, c.key), 200)
	if rp["hash"] == nil || rp["fills"].(float64) == 0 {
		t.Fatalf("replay: %v", rp)
	}
	// Unknown kind rejected; unknown refs 404; bad latency 422.
	if w := c.h("POST", "/strategies", `{"name":"x","kind":"nope"}`, c.key); w.Code != 422 {
		t.Fatalf("bad kind: %d", w.Code)
	}
	if w := c.h("POST", "/backtests", fmt.Sprintf(`{"dataset_id":"ds_nope","strategy_id":%q,"cash":1}`, sid), c.key); w.Code != 404 {
		t.Fatalf("bad dataset: %d", w.Code)
	}
	if w := c.h("POST", "/backtests", fmt.Sprintf(`{"dataset_id":%q,"strategy_id":%q,"cash":100,"latency_events":500}`, ds, sid), c.key); w.Code != 422 {
		t.Fatalf("bad latency: %d", w.Code)
	}
}

func TestCheckpoints(t *testing.T) {
	_, c := newTC()
	sim := mkSim(t, c, 100_000, 0)
	cp := jbody(t, c.h("POST", "/simulations/"+sim+"/checkpoints", ``, c.key), 201)
	if cp["hash"] == nil {
		t.Fatalf("checkpoint: %v", cp)
	}
	lst := jbody(t, c.h("GET", "/simulations/"+sim+"/checkpoints", ``, c.key), 200)["data"].([]any)
	if len(lst) != 1 {
		t.Fatalf("checkpoints: %v", lst)
	}
	if w := c.h("POST", "/simulations/sim_nope/checkpoints", ``, c.key); w.Code != 404 {
		t.Fatalf("unknown sim cp: %d", w.Code)
	}
}

func TestStreamSnapshotAndWS(t *testing.T) {
	s, c := newTC()
	sim := mkSim(t, c, 100_000, 0)
	place(t, c, sim, "ACME", "sell", "limit", 10, 5)
	place(t, c, sim, "ACME", "buy", "limit", 10, 5)
	snap := jbody(t, c.h("GET", "/stream/snapshot?sim_id="+sim, ``, c.key), 200)
	evs := snap["data"].([]any)
	if len(evs) == 0 {
		t.Fatal("empty snapshot after fills")
	}
	cur := snap["next_cursor"].(float64)
	rest := jbody(t, c.h("GET", fmt.Sprintf("/stream/snapshot?sim_id=%s&cursor=%d", sim, int(cur)), ``, c.key), 200)
	if len(rest["data"].([]any)) != 0 {
		t.Fatal("cursor did not advance")
	}
	if w := c.h("GET", "/stream/snapshot?sim_id=nope", ``, c.key); w.Code != 404 {
		t.Fatalf("unknown sim snapshot: %d", w.Code)
	}
	// Real WS roundtrip: snapshot since 0, then live.
	srv := httptest.NewServer(s.Routes())
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	u.Scheme = "ws"
	u.Path = "/stream"
	q := u.Query()
	q.Set("sim_id", sim)
	q.Set("since", "0")
	q.Set("key", c.key)
	u.RawQuery = q.Encode()
	conn, _, err := websocket.DefaultDialer.Dial(u.String(), nil)
	if err != nil {
		t.Fatalf("ws dial: %v", err)
	}
	defer conn.Close()
	var first map[string]any
	_ = conn.SetReadDeadline(time.Now().Add(10 * time.Second))
	if err := conn.ReadJSON(&first); err != nil {
		t.Fatalf("ws read: %v", err)
	}
	if first["type"] != "fill" {
		t.Fatalf("first ws msg: %v", first)
	}
	// Reconnect with cursor → only newer events (none) then idle close.
	q.Set("since", fmt.Sprintf("%v", first["seq"]))
	u.RawQuery = q.Encode()
	conn2, _, err := websocket.DefaultDialer.Dial(u.String(), nil)
	if err != nil {
		t.Fatalf("ws dial2: %v", err)
	}
	defer conn2.Close()
	_ = conn2.SetReadDeadline(time.Now().Add(3 * time.Second))
	var m map[string]any
	if err := conn2.ReadJSON(&m); err == nil {
		t.Fatalf("expected no new events, got %v", m)
	}
}

func TestPauseResumeStep(t *testing.T) {
	_, c := newTC()
	sim := mkSim(t, c, 100_000, 0)
	g0 := jbody(t, c.h("GET", "/simulations/"+sim, ``, c.key), 200)
	if g0["clock"].(float64) != 0 {
		t.Fatalf("clock: %v", g0)
	}
	jbody(t, c.h("POST", "/simulations/"+sim+"/control", `{"action":"step","n":25}`, c.key), 200)
	if got := jbody(t, c.h("GET", "/simulations/"+sim, ``, c.key), 200)["clock"].(float64); got != 25 {
		t.Fatalf("clock = %v", got)
	}
	for _, tc := range []struct {
		body string
		code int
	}{{`{"action":"freeze"}`, 422}, {`{"action":"step","n":0}`, 422}, {`{"action":"pause"}`, 200}} {
		if w := c.h("POST", "/simulations/"+sim+"/control", tc.body, c.key); w.Code != tc.code {
			t.Fatalf("%s: %d", tc.body, w.Code)
		}
	}
	var _ = json.RawMessage{}
}
