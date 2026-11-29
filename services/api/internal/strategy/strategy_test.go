package strategy

import "testing"

func TestTwapSlices(t *testing.T) {
	p := map[string]float64{"parent_qty": 20, "window": 5, "side": 1}
	v := View{TS: 1, Symbol: "ACME", Price: 100, Position: 8}
	a := Builtins["twap"](p, nil, v)
	if a.Side != "buy" || a.Qty != 4 {
		t.Fatalf("twap: %+v", a)
	}
	v.Position = 20
	if a := Builtins["twap"](p, nil, v); a.Side != "hold" {
		t.Fatalf("twap done: %+v", a)
	}
	if a := Builtins["twap"](map[string]float64{}, nil, v); a.Side != "hold" {
		t.Fatalf("twap invalid params: %+v", a)
	}
}

func TestMeanrevBands(t *testing.T) {
	var hist []View
	for i := int64(0); i < 10; i++ {
		hist = append(hist, View{TS: i, Price: 100})
	}
	p := map[string]float64{"lookback": 5, "size": 2, "band": 0.01}
	if a := Builtins["meanrev"](p, hist, View{Price: 98}); a.Side != "buy" || a.Qty != 2 {
		t.Fatalf("dip: %+v", a)
	}
	if a := Builtins["meanrev"](p, hist, View{Price: 102}); a.Side != "sell" || a.Qty != 2 {
		t.Fatalf("rip: %+v", a)
	}
	if a := Builtins["meanrev"](p, hist, View{Price: 100}); a.Side != "hold" {
		t.Fatalf("mid: %+v", a)
	}
	if a := Builtins["meanrev"](p, hist[:3], View{Price: 50}); a.Side != "hold" {
		t.Fatalf("short hist must hold: %+v", a)
	}
}

func TestUnknownKindRejected(t *testing.T) {
	if _, ok := Builtins["nope"]; ok {
		t.Fatal("unknown kind exists")
	}
}
