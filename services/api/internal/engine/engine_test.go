package engine

import "testing"

func TestFIFOEqualPrice(t *testing.T) {
	b := &Book{}
	m1 := &Order{ID: "m1", Side: Sell, Type: Limit, Price: 10, Qty: 50}
	m2 := &Order{ID: "m2", Side: Sell, Type: Limit, Price: 10, Qty: 50}
	b.Submit(m1)
	b.Submit(m2)
	tk := &Order{ID: "t", Side: Buy, Type: Limit, Price: 10, Qty: 60}
	fills := b.Submit(tk)
	if len(fills) != 2 {
		t.Fatalf("fills = %d, want 2", len(fills))
	}
	if fills[0].MakerID != "m1" || fills[0].Qty != 50 {
		t.Fatalf("first fill must drain m1: %+v", fills[0])
	}
	if fills[1].MakerID != "m2" || fills[1].Qty != 10 {
		t.Fatalf("second fill must take 10 from m2: %+v", fills[1])
	}
	if m1.Status != "filled" || m2.Status != "partial" || m2.Open() != 40 {
		t.Fatalf("states: %s %s open=%d", m1.Status, m2.Status, m2.Open())
	}
}

func TestPricePriority(t *testing.T) {
	b := &Book{}
	b.Submit(&Order{ID: "hi", Side: Sell, Type: Limit, Price: 12, Qty: 10})
	b.Submit(&Order{ID: "lo", Side: Sell, Type: Limit, Price: 9, Qty: 10})
	fills := b.Submit(&Order{ID: "t", Side: Buy, Type: Limit, Price: 12, Qty: 10})
	if len(fills) != 1 || fills[0].MakerID != "lo" || fills[0].Price != 9 {
		t.Fatalf("best price must win: %+v", fills)
	}
}

func TestMarketRemainderCancelled(t *testing.T) {
	b := &Book{}
	b.Submit(&Order{ID: "m", Side: Sell, Type: Limit, Price: 10, Qty: 5})
	tk := &Order{ID: "t", Side: Buy, Type: Market, Qty: 20}
	fills := b.Submit(tk)
	if len(fills) != 1 || fills[0].Qty != 5 {
		t.Fatalf("fills: %+v", fills)
	}
	if tk.Status != "cancelled" || tk.Filled != 5 {
		t.Fatalf("market remainder must cancel: %+v", tk)
	}
	if len(b.Asks) != 0 {
		t.Fatal("book must be empty")
	}
}

func TestStopTriggerPolicy(t *testing.T) {
	b := &Book{Last: 100}
	b.Submit(&Order{ID: "m", Side: Sell, Type: Limit, Price: 100, Qty: 10})
	st := &Order{ID: "s", Side: Buy, Type: Stop, StopPrice: 100, Qty: 5}
	st.Seq = b.NextSeq()
	b.Stops = append(b.Stops, st)
	// Trade at 100 triggers the buy stop (>= stop), which lifts the ask.
	fills := b.Submit(&Order{ID: "t", Side: Buy, Type: Limit, Price: 100, Qty: 1})
	if len(fills) != 2 { // taker fill + stop fill
		t.Fatalf("fills = %d, want taker + triggered stop", len(fills))
	}
	if st.Status != "filled" {
		t.Fatalf("stop status = %s", st.Status)
	}
	// No last price → no trigger.
	b2 := &Book{}
	s2 := &Order{ID: "s2", Side: Sell, Type: Stop, StopPrice: 50, Qty: 5}
	s2.Seq = b2.NextSeq()
	b2.Stops = append(b2.Stops, s2)
	b2.Submit(&Order{ID: "m2", Side: Sell, Type: Limit, Price: 60, Qty: 5})
	if len(b2.Stops) != 1 {
		t.Fatal("stop must not trigger without a last price")
	}
}

func TestCancelSemantics(t *testing.T) {
	b := &Book{}
	o := &Order{ID: "o", Side: Buy, Type: Limit, Price: 10, Qty: 5}
	b.Submit(o)
	got, ok := b.Cancel("o")
	if !ok || got.Status != "cancelled" || len(b.Bids) != 0 {
		t.Fatalf("cancel: %v %v", got, ok)
	}
	if _, ok := b.Cancel("o"); ok {
		t.Fatal("double cancel must fail")
	}
	if _, ok := b.Cancel("nope"); ok {
		t.Fatal("unknown cancel must fail")
	}
}

func TestQuantityConservation(t *testing.T) {
	b := &Book{}
	var total int64
	makers := []int64{30, 40, 50}
	for i, q := range makers {
		total += q
		b.Submit(&Order{ID: string(rune('a' + i)), Side: Sell, Type: Limit, Price: 10, Qty: q})
	}
	tk := &Order{ID: "t", Side: Buy, Type: Limit, Price: 10, Qty: total + 100}
	var filled int64
	for _, f := range b.Submit(tk) {
		filled += f.Qty
	}
	if filled != total || tk.Filled != total || tk.Open() != 100 {
		t.Fatalf("conservation violated: filled=%d open=%d", filled, tk.Open())
	}
	// Makers fully drained; only the taker's own 100-lot remainder rests.
	var resting int64
	for _, m := range append(b.Asks, b.Bids...) {
		resting += m.Open()
	}
	if resting != 100 {
		t.Fatalf("resting = %d, want taker remainder 100", resting)
	}
	for _, m := range b.Asks {
		t.Fatalf("ask book must be empty, has %+v", m)
	}
}
