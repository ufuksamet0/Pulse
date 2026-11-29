// Package backtest: dataset-driven runs against the real matching engine.
//
// Liquidity model (documented synthetic): each dataset tick offers transient
// liquidity — a synthetic maker at the tick price (shifted by slippage
// against the taker) for at most the tick qty. The strategy taker matches
// through the real engine, settles through the real ledger, under the real
// risk policy. Nothing here resembles a live market.
package backtest

import (
	"fmt"
	"math"
	"sort"
	"time"

	"pulse/api/internal/engine"
	"pulse/api/internal/ledger"
	"pulse/api/internal/store"
	"pulse/api/internal/strategy"
)

// Run executes a backtest synchronously (datasets are small). Returns metrics.
func Run(s *store.SimStore, bt *store.Backtest) error {
	st, ok := s.Strategies[bt.StrategyID]
	if !ok {
		return fmt.Errorf("strategy not found")
	}
	rule, ok := strategy.Builtins[st.Kind]
	if !ok {
		return fmt.Errorf("unknown strategy kind %q", st.Kind)
	}
	evs, ok := s.Events[bt.DatasetID]
	if !ok || len(evs) == 0 {
		return fmt.Errorf("dataset empty")
	}
	sim, ok := s.Sims[bt.SimID]
	if !ok {
		return fmt.Errorf("sim not found")
	}
	// Strategy key owns its fills (isolated account per backtest).
	key := "bt:" + bt.ID
	sim.Cash[key] = bt.Cash
	pending := []strategy.Action{} // latency queue
	var hist []strategy.View
	equity := []float64{float64(bt.Cash)}
	var turnoverBase int64
	for i, e := range evs {
		pos := simPos(sim, key, e.Symbol)
		view := strategy.View{TS: e.TS, Symbol: e.Symbol, Price: e.Price, Qty: e.Qty,
			Position: pos.Qty, Cash: sim.Cash[key]}
		// Only the prefix is visible: hist has exactly i entries here.
		act := rule(st.Params, hist, view)
		hist = append(hist, view)
		pending = append(pending, act)
		var exec strategy.Action
		if len(pending) > bt.Latency {
			exec = pending[0]
			pending = pending[1:]
		} else {
			exec = strategy.Action{Side: "hold"}
		}
		if exec.Side == "hold" || exec.Qty <= 0 {
			equity = append(equity, equityOf(sim, key, e.Symbol, e.Price, bt.Cash))
			continue
		}
		qty := exec.Qty
		if qty > e.Qty {
			qty = e.Qty // transient liquidity cap
		}
		slip := e.Price * bt.SlippageBps / 10000
		var makerPx int64
		var takerSide engine.Side
		if exec.Side == "buy" {
			takerSide = engine.Buy
			makerPx = e.Price + slip
		} else {
			takerSide = engine.Sell
			makerPx = e.Price - slip
			if makerPx < 1 {
				makerPx = 1
			}
		}
		// Synthetic maker + strategy taker through the real engine.
		book := simBook(sim, e.Symbol)
		mk := &engine.Order{ID: fmt.Sprintf("syn-%d", i), Side: opp(takerSide),
			Type: engine.Limit, Price: makerPx, Qty: qty}
		book.Submit(mk)
		tk := &engine.Order{ID: fmt.Sprintf("tk-%d", i), Side: takerSide,
			Type: engine.Limit, Price: makerPx, Qty: qty}
		fills := book.Submit(tk)
		settleFills(sim, e.Symbol, fills, key, bt.FeeBps)
		turnoverBase += e.Price * qty
		equity = append(equity, equityOf(sim, key, e.Symbol, e.Price, bt.Cash))
		_ = i
	}
	_ = turnoverBase
	bt.Status = "succeeded"
	bt.StrategyPnl = int64(equity[len(equity)-1]) - bt.Cash
	fees := int64(0)
	for _, f := range sim.Fills {
		fees += f.Fee
	}
	bt.Fees = fees
	bt.Turnover = float64(turnoverBase) / float64(bt.Cash)
	bt.Sharpe = sharpe(equity)
	bt.Drawdown = drawdown(equity)
	bt.BaselinePnl = baseline(evs, bt.Cash)
	return nil
}

func opp(s engine.Side) engine.Side {
	if s == engine.Buy {
		return engine.Sell
	}
	return engine.Buy
}

func simBook(sim *store.Sim, sym string) *engine.Book {
	b, ok := sim.Books[sym]
	if !ok {
		b = &engine.Book{}
		sim.Books[sym] = b
	}
	return b
}

func simPos(sim *store.Sim, key, sym string) *ledger.Position {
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

func equityOf(sim *store.Sim, key, sym string, last, cash0 int64) float64 {
	_ = cash0
	cash := sim.Cash[key]
	if _, ok := sim.Cash[key]; !ok {
		cash = sim.Cash0
	}
	p := simPos(sim, key, sym)
	b := simBook(sim, sym)
	px := last
	if b.Last > 0 {
		px = b.Last
	}
	return float64(cash + p.Qty*px)
}

func settleFills(sim *store.Sim, symbol string, fills []engine.Fill, key string, feeBps int64) {
	for _, f := range fills {
		parties := []struct {
			k   string
			buy bool
		}{{key, f.TakerBuy}, {"synthetic", !f.TakerBuy}}
		for _, p := range parties {
			eventID := fmt.Sprintf("fill-%d:%s", f.Seq, p.k)
			if sim.Settled[eventID] {
				continue
			}
			pos := simPos(sim, p.k, symbol)
			e, _, err := ledger.ApplyFill(eventID, p.k, symbol, p.buy, f.Price, f.Qty, feeBps, pos)
			if err != nil {
				continue
			}
			sim.Journal = append(sim.Journal, e)
			sim.Settled[eventID] = true
			if p.k == key {
				if l := e.Lines; len(l) > 0 {
					for _, ln := range l {
						if ln.Account == "cash:"+p.k {
							sim.Cash[p.k] += ln.Amount
						}
					}
				}
				sim.Fills = append(sim.Fills, store.FillRec{Fill: f, SimID: sim.ID, Symbol: symbol,
					Fee: (f.Price*f.Qty*feeBps + 5000) / 10000, EventID: eventID})
				if p.k == key {
					sim.EmitFeed("fill", fmt.Sprintf("%d %d", f.Seq, f.Qty), time.Now().Unix())
				}
			}
		}
		sim.Clock++
	}
}

// Metrics over the equity curve. Annualization: per-event returns treated as
// daily, × sqrt(252). Explicit, documented, not claimed as finance-grade.
func sharpe(equity []float64) float64 {
	if len(equity) < 3 {
		return 0
	}
	rs := make([]float64, 0, len(equity)-1)
	for i := 1; i < len(equity); i++ {
		if equity[i-1] <= 0 {
			return 0
		}
		rs = append(rs, (equity[i]-equity[i-1])/equity[i-1])
	}
	mean := 0.0
	for _, r := range rs {
		mean += r
	}
	mean /= float64(len(rs))
	v := 0.0
	for _, r := range rs {
		v += (r - mean) * (r - mean)
	}
	v /= float64(len(rs))
	if v <= 0 {
		return 0
	}
	return mean / math.Sqrt(v) * math.Sqrt(252)
}

func drawdown(equity []float64) float64 {
	peak := equity[0]
	maxDD := 0.0
	for _, e := range equity {
		if e > peak {
			peak = e
		}
		if peak > 0 {
			dd := (peak - e) / peak
			if dd > maxDD {
				maxDD = dd
			}
		}
	}
	return maxDD
}

// baseline: spend up to cash at first price, hold to last.
func baseline(evs []store.MarketEvent, cash int64) int64 {
	if len(evs) == 0 || evs[0].Price <= 0 {
		return 0
	}
	qty := cash / evs[0].Price
	sort.Slice(evs, func(i, j int) bool { return evs[i].Seq < evs[j].Seq })
	return qty*evs[len(evs)-1].Price - qty*evs[0].Price
}
