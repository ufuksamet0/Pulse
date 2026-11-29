// Package strategy: versioned rule strategies on a restricted market view.
//
// A strategy is a pure function of (params, history ≤ now). The backtest loop
// only ever passes the prefix of events up to the current virtual time, so a
// strategy cannot see the future by construction. Tested explicitly.
package strategy

// View is the only market data a strategy may observe.
type View struct {
	TS       int64 // event time
	Symbol   string
	Price    int64 // ticks
	Qty      int64 // lots printed
	Position int64 // current lots (signed)
	Cash     int64 // minor units
}

// Action is a strategy decision.
type Action struct {
	Side string // buy|sell|hold
	Qty  int64
}

// Rule evaluates the view + full visible history prefix.
type Rule func(params map[string]float64, hist []View, now View) Action

// Builtins are labeled demo rules, not alpha.
var Builtins = map[string]Rule{
	"twap":     twap,
	"meanrev":  meanrev,
	"hold":     hold,
	"momentum": momentum,
}

// twap slices parentQty over window events: qty per event. Progress is read
// from the live position, so the parent must start flat (enforced by loop).
func twap(params map[string]float64, hist []View, now View) Action {
	parent := int64(params["parent_qty"])
	window := int64(params["window"])
	side := params["side"] // 1 = buy, -1 = sell
	if window <= 0 || parent <= 0 {
		return Action{Side: "hold"}
	}
	per := parent / window
	if per <= 0 {
		per = 1
	}
	var done int64
	if side < 0 {
		done = -now.Position
	} else {
		done = now.Position
	}
	remain := parent - done
	if remain <= 0 {
		return Action{Side: "hold"}
	}
	q := per
	if q > remain {
		q = remain
	}
	if side < 0 {
		return Action{Side: "sell", Qty: q}
	}
	return Action{Side: "buy", Qty: q}
}

// meanrev buys below trailing mean, sells above (bounded size).
func meanrev(params map[string]float64, hist []View, now View) Action {
	lookback := int(params["lookback"])
	if lookback <= 0 {
		lookback = 5
	}
	size := int64(params["size"])
	if size <= 0 {
		size = 1
	}
	if len(hist) < lookback {
		return Action{Side: "hold"}
	}
	var sum int64
	for _, v := range hist[len(hist)-lookback:] {
		sum += v.Price
	}
	mean := float64(sum) / float64(lookback)
	px := float64(now.Price)
	band := params["band"]
	if band <= 0 {
		band = 0.01
	}
	if px < mean*(1-band) {
		if now.Position >= size*3 {
			return Action{Side: "hold"}
		}
		return Action{Side: "buy", Qty: size}
	}
	if px > mean*(1+band) {
		if now.Position <= -size*3 {
			return Action{Side: "hold"}
		}
		return Action{Side: "sell", Qty: size}
	}
	return Action{Side: "hold"}
}

func hold(params map[string]float64, hist []View, now View) Action {
	_, _, _ = params, hist, now
	return Action{Side: "hold"}
}

// momentum follows the last move direction with a cap.
func momentum(params map[string]float64, hist []View, now View) Action {
	size := int64(params["size"])
	if size <= 0 {
		size = 1
	}
	if len(hist) < 2 {
		return Action{Side: "hold"}
	}
	prev := hist[len(hist)-1].Price
	if now.Price > prev && now.Position < size*2 {
		return Action{Side: "buy", Qty: size}
	}
	if now.Price < prev && now.Position > -size*2 {
		return Action{Side: "sell", Qty: size}
	}
	return Action{Side: "hold"}
}
