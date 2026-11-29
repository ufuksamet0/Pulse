package store

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"pulse/api/internal/engine"
	"pulse/api/internal/ledger"
)

// TestRestartDurability proves a restarted server recomputes identical
// economics from Postgres: same cash, same positions, same journal balance.
// Requires TEST_DATABASE_URL (skipped otherwise, never silently "passing").
func TestRestartDurability(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set: restart durability needs a real Postgres")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	pool, err := Pool(ctx, url)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	if err := EnsureSchema(ctx, pool); err != nil {
		t.Fatalf("schema: %v", err)
	}
	phase := "pre"
	cleanup := func() {
		cctx, ccancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer ccancel()
		for _, q := range []string{
			`DELETE FROM feed WHERE sim_id='tst_sim'`,
		`DELETE FROM journal WHERE sim_id='tst_sim'`,
		`DELETE FROM fills WHERE sim_id='tst_sim'`,
		`DELETE FROM sim_orders WHERE sim_id='tst_sim'`,
		`DELETE FROM checkpoints WHERE sim_id='tst_sim'`,
		`DELETE FROM sims WHERE id='tst_sim'`,
		`DELETE FROM market_events WHERE dataset_id='tst_ds'`,
		`DELETE FROM datasets WHERE id='tst_ds'`,
	} {
			if _, err := pool.Exec(cctx, q); err != nil {
				t.Fatalf("cleanup[%s]: %v", phase, err)
			}
		}
	}
	cleanup()
	phase = "post"
	t.Cleanup(func() {
		cleanup()
		pool.Close()
	})
	syncer := &Syncer{Pool: pool}
	mem := NewSimStore()
	ds := &Dataset{ID: "tst_ds", Name: "t", SHA: "sha256:x", Rows: 2, Status: "active", CreatedAt: time.Now().UTC()}
	syncer.Dataset(ctx, ds, []MarketEvent{
		{DatasetID: ds.ID, Seq: 1, TS: 1, Symbol: "ACME", Price: 100, Qty: 10},
		{DatasetID: ds.ID, Seq: 2, TS: 2, Symbol: "ACME", Price: 101, Qty: 10},
	})
	sim := &Sim{ID: "tst_sim", DatasetID: ds.ID, Seed: 7, Cash0: 100000, FeeBps: 10, Status: "open",
		Books: map[string]*engine.Book{}, Cash: map[string]int64{"k1": 100000},
		Pos: map[string]map[string]*ledger.Position{}, Settled: map[string]bool{},
		Orders: map[string]*SimOrder{}, CreatedAt: time.Now().UTC()}
	mem.Sims[sim.ID] = sim
	syncer.Sim(ctx, sim)
	// Two makers + taker through the real engine + ledger.
	book := &engine.Book{}
	sim.Books["ACME"] = book
	mk := func(id, side string, price, qty int64) *SimOrder {
		o := &SimOrder{SimID: sim.ID, KeyID: "k1", Symbol: "ACME"}
		sd := engine.Buy
		if side == "sell" {
			sd = engine.Sell
		}
		o.Order = engine.Order{ID: id, Side: sd, Type: engine.Limit, Price: price, Qty: qty, Status: "open"}
		book.Submit(&o.Order)
		sim.Orders[id] = o
		// Route persists both placement and every fill-driven update; mirror that.
		syncer.Order(ctx, o)
		for _, other := range sim.Orders {
			syncer.Order(ctx, other)
		}
		return o
	}
	mk("tst_m1", "sell", 100, 100)
	mk("tst_m2", "sell", 101, 50)
	tk := mk("tst_t1", "buy", 101, 120)
	// Engine matched: 100@100 + 20@101.
	if tk.Filled != 120 || tk.Status != "filled" {
		t.Fatalf("taker: %+v", tk.Order)
	}
	fseq := int64(0)
	settle := func(takerID, makerID string, price, qty int64, takerBuy bool) {
		fseq++
		f := FillRec{Fill: engine.Fill{Seq: fseq, TakerID: takerID, MakerID: makerID, Price: price, Qty: qty, TakerBuy: takerBuy},
			SimID: sim.ID, Symbol: "ACME", Fee: (price*qty*sim.FeeBps + 5000) / 10000, EventID: fmt.Sprintf("fill-%d:k1", fseq)}
		for _, party := range []struct {
			key string
			buy bool
		}{{"k1", takerBuy}, {"k1", !takerBuy}} {
			_ = party
		}
		pos := simPosOf(sim, "k1", "ACME")
		e, _, err := ledger.ApplyFill(f.EventID, "k1", "ACME", takerBuy, price, qty, sim.FeeBps, pos)
		if err != nil {
			t.Fatal(err)
		}
		sim.Journal = append(sim.Journal, e)
		sim.Settled[f.EventID] = true
		for _, l := range e.Lines {
			if l.Account == "cash:k1" {
				sim.Cash["k1"] += l.Amount
			}
		}
		sim.Fills = append(sim.Fills, f)
		syncer.Fill(ctx, f)
		syncer.Journal(ctx, sim.ID, e)
	}
	settle("tst_t1", "tst_m1", 100, 100, true)
	settle("tst_t1", "tst_m2", 101, 20, true)
	syncer.Sim(ctx, sim)
	before := map[string]int64{"cash": sim.Cash["k1"], "pos": simPosOf(sim, "k1", "ACME").Qty,
		"fills": int64(len(sim.Fills)), "journal": int64(len(sim.Journal))}

	// Restart: fresh memory, load from PG.
	fresh := NewSimStore()
	if err := Load(ctx, pool, fresh); err != nil {
		t.Fatalf("load: %v", err)
	}
	got, ok := fresh.Sims["tst_sim"]
	if !ok {
		t.Fatal("sim missing after load")
	}
	if got.Cash["k1"] != before["cash"] {
		t.Fatalf("cash = %d, want %d", got.Cash["k1"], before["cash"])
	}
	if got.Pos["k1"]["ACME"].Qty != before["pos"] {
		t.Fatalf("pos = %d, want %d", got.Pos["k1"]["ACME"].Qty, before["pos"])
	}
	if len(got.Fills) != int(before["fills"]) || len(got.Journal) != int(before["journal"]) {
		t.Fatalf("fills=%d journal=%d, want %d %d", len(got.Fills), len(got.Journal), before["fills"], before["journal"])
	}
	var sum int64
	for _, e := range got.Journal {
		for _, l := range e.Lines {
			sum += l.Amount
		}
	}
	if sum != 0 {
		t.Fatal("journal unbalanced after load")
	}
	if len(got.Books["ACME"].Asks) != 1 || got.Books["ACME"].Asks[0].Open() != 30 {
		t.Fatalf("book not rebuilt: %+v", got.Books["ACME"])
	}
}

func simPosOf(sim *Sim, key, sym string) *ledger.Position {
	m, ok := sim.Pos[key]
	if !ok {
		m = map[string]*ledger.Position{}
		sim.Pos[key] = m
	}
	p, ok := m[sym]
	if !ok {
		p = &ledger.Position{}
		m[sym] = p
	}
	return p
}
