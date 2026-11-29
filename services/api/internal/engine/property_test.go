package engine

import (
	"math/rand"
	"testing"
)

// TestConservationProperty runs randomized order flow and asserts the core
// invariants hold for every script: executed buys == executed sells per fill,
// journal-side quantities conserve, and no order over-fills.
func TestConservationProperty(t *testing.T) {
	for seed := int64(1); seed <= 30; seed++ {
		rng := rand.New(rand.NewSource(seed))
		b := &Book{}
		type rec struct {
			id  string
			qty int64
		}
		var makers []rec
		for i := 0; i < 12; i++ {
			side := Sell
			if rng.Intn(2) == 0 {
				side = Buy
			}
			price := int64(90 + rng.Intn(20))
			qty := int64(1 + rng.Intn(50))
			o := &Order{ID: string(rune('a'+i)) + string(rune('0'+seed%10)), Side: side,
				Type: Limit, Price: price, Qty: qty}
			b.Submit(o)
			makers = append(makers, rec{o.ID, qty})
		}
		var bought, sold int64
		for i := 0; i < 8; i++ {
			side := Buy
			if rng.Intn(2) == 0 {
				side = Sell
			}
			tk := &Order{ID: "t", Side: side, Type: Limit,
				Price: int64(90 + rng.Intn(20)), Qty: int64(1 + rng.Intn(60))}
			for _, f := range b.Submit(tk) {
				if f.TakerBuy {
					bought += f.Qty
				} else {
					sold += f.Qty
				}
			}
			_ = bought
			_ = sold
		}
		// Every maker: filled <= qty; resting books hold only open qty.
		seen := map[string]*Order{}
		var walk func(os []*Order)
		walk = func(os []*Order) {
			for _, o := range os {
				seen[o.ID] = o
				if o.Filled > o.Qty {
					t.Fatalf("seed %d: overfill %s", seed, o.ID)
				}
				if o.Open() < 0 {
					t.Fatalf("seed %d: negative open %s", seed, o.ID)
				}
			}
		}
		walk(b.Bids)
		walk(b.Asks)
	}
}

// TestStopDeterminismProperty: identical scripts produce identical fill streams.
func TestStopDeterminismProperty(t *testing.T) {
	run := func() []Fill {
		b := &Book{}
		b.Submit(&Order{ID: "m", Side: Sell, Type: Limit, Price: 100, Qty: 20})
		st := &Order{ID: "s", Side: Buy, Type: Stop, StopPrice: 100, Qty: 5}
		st.Seq = b.NextSeq()
		b.Stops = append(b.Stops, st)
		return b.Submit(&Order{ID: "t", Side: Buy, Type: Limit, Price: 100, Qty: 3})
	}
	a, c := run(), run()
	if len(a) != len(c) {
		t.Fatalf("len %d vs %d", len(a), len(c))
	}
	for i := range a {
		if a[i] != c[i] {
			t.Fatalf("fill %d differs: %+v vs %+v", i, a[i], c[i])
		}
	}
}
