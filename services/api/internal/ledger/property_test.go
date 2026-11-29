package ledger

import (
	"math/rand"
	"testing"
)

// TestJournalAlwaysBalances: every generated entry balances, and cash legs
// net to the negative of position+fee legs (money conservation).
func TestJournalAlwaysBalances(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	pos := &Position{}
	var cash int64 = 1_000_000
	var netQty, netValue, fees int64
	for i := 0; i < 200; i++ {
		buy := rng.Intn(2) == 0
		price := int64(1 + rng.Intn(500))
		qty := int64(1 + rng.Intn(20))
		e, _, err := ApplyFill("e"+string(rune(i)), "k", "S", buy, price, qty, 10, pos)
		if err != nil {
			t.Fatal(err)
		}
		var sum int64
		for _, l := range e.Lines {
			sum += l.Amount
			if l.Account == "cash:k" {
				cash += l.Amount
			}
			if l.Account == "fee" {
				fees += l.Amount
			}
		}
		if sum != 0 {
			t.Fatalf("iter %d unbalanced: %+v", i, e)
		}
		if buy {
			netQty += qty
			netValue += price * qty
		} else {
			netQty -= qty
			netValue -= price * qty
		}
	}
	if pos.Qty != netQty {
		t.Fatalf("position %d != net traded %d", pos.Qty, netQty)
	}
	// Cash conservation: started 1e6, spent netValue + fees (sells are negative spend).
	spent := netValue + fees
	if cash != 1_000_000-spent {
		t.Fatalf("cash = %d, want %d (net traded %d + fees %d)", cash, 1_000_000-spent, netValue, fees)
	}
}
