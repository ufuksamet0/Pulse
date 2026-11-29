package ledger

import "testing"

func TestBalancedBuyAndSell(t *testing.T) {
	pos := &Position{}
	e, realized, err := ApplyFill("e1", "k", "ACME", true, 100, 10, 10, pos)
	if err != nil {
		t.Fatal(err)
	}
	if !e.Balanced() {
		t.Fatal("buy entry unbalanced")
	}
	// value 1000 + fee (1000*10+5000)/10000 = 1 → cash -1001
	if pos.Qty != 10 || pos.AvgPrice != 100 {
		t.Fatalf("pos: %+v", pos)
	}
	if realized != 0 {
		t.Fatalf("realized on open = %d", realized)
	}
	e2, realized, err := ApplyFill("e2", "k", "ACME", false, 110, 4, 10, pos)
	if err != nil || !e2.Balanced() {
		t.Fatalf("sell: %v balanced=%v", err, e2.Balanced())
	}
	if realized != (110-100)*4 {
		t.Fatalf("realized = %d, want 40", realized)
	}
	if pos.Qty != 6 {
		t.Fatalf("pos qty = %d", pos.Qty)
	}
}

func TestAvgCostFlip(t *testing.T) {
	pos := &Position{}
	if _, _, err := ApplyFill("e1", "k", "S", true, 100, 10, 0, pos); err != nil {
		t.Fatal(err)
	}
	// Sell through into short: closes 10 @+20, opens short 5 @120.
	_, realized, err := ApplyFill("e2", "k", "S", false, 120, 15, 0, pos)
	if err != nil {
		t.Fatal(err)
	}
	if realized != 20*10 {
		t.Fatalf("realized = %d", realized)
	}
	if pos.Qty != -5 || pos.AvgPrice != 120 {
		t.Fatalf("pos: %+v", pos)
	}
}

func TestInvalidFillRejected(t *testing.T) {
	if _, _, err := ApplyFill("e", "k", "S", true, -5, 10, 0, &Position{}); err == nil {
		t.Fatal("negative price accepted")
	}
	if _, _, err := ApplyFill("e", "k", "S", true, 5, 0, 0, &Position{}); err == nil {
		t.Fatal("zero qty accepted")
	}
}
