package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"pulse/api/internal/engine"
	"pulse/api/internal/ledger"
	"pulse/api/internal/store"
)

// ---- simulations ----

func (s *Server) handleCreateSim(w http.ResponseWriter, r *http.Request) {
	c := cid(r)
	var in struct {
		DatasetID string `json:"dataset_id"`
		Seed      int64  `json:"seed"`
		Cash      int64  `json:"cash"`
		FeeBps    int64  `json:"fee_bps"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeProblem(w, c, 400, "Bad Request", "invalid JSON")
		return
	}
	if in.Cash <= 0 || in.Cash > 1_000_000_000_000 {
		writeProblem(w, c, 422, "Unprocessable", "cash must be positive minor units (<= 1e12)")
		return
	}
	if in.FeeBps < 0 || in.FeeBps > 10000 {
		writeProblem(w, c, 422, "Unprocessable", "fee_bps must be 0..10000")
		return
	}
	s.Sims.Mu.Lock()
	defer s.Sims.Mu.Unlock()
	sim := &store.Sim{ID: newID("sim"), DatasetID: in.DatasetID, Seed: in.Seed,
		Cash0: in.Cash, FeeBps: in.FeeBps, Status: "open",
		Books: map[string]*engine.Book{}, Cash: map[string]int64{},
		Pos: map[string]map[string]*ledger.Position{}, Settled: map[string]bool{},
		Orders: map[string]*store.SimOrder{}, CreatedAt: time.Now().UTC()}
	if in.DatasetID != "" {
		evs, ok := s.Sims.Events[in.DatasetID]
		if !ok {
			writeProblem(w, c, 404, "Not Found", "dataset")
			return
		}
		// Seed last prices from the dataset tail (documented reference, not a trade).
		for _, e := range evs {
			b := bookOf(sim, e.Symbol)
			if b.Last == 0 {
				b.Last = e.Price
			}
		}
		for _, e := range evs {
			bookOf(sim, e.Symbol).Last = e.Price
		}
	}
	s.Sims.Sims[sim.ID] = sim
	s.Sync.Sim(r.Context(), sim)
	s.Store.Log(s.actorOf(r), "sim.create", sim.ID)
	writeJSON(w, 201, map[string]any{"id": sim.ID, "status": sim.Status, "cash": in.Cash,
		"fee_bps": in.FeeBps, "seed": in.Seed}, c)
}

func bookOf(sim *store.Sim, symbol string) *engine.Book {
	b, ok := sim.Books[symbol]
	if !ok {
		b = &engine.Book{}
		sim.Books[symbol] = b
	}
	return b
}

func posOf(sim *store.Sim, key, symbol string) *ledger.Position {
	m, ok := sim.Pos[key]
	if !ok {
		m = map[string]*ledger.Position{}
		sim.Pos[key] = m
	}
	p, ok := m[symbol]
	if !ok {
		p = &ledger.Position{}
		m[symbol] = p
	}
	return p
}

// ---- risk ----

func (s *Server) riskCheck(sim *store.Sim, key, symbol string, side engine.Side, price, qty int64) (string, bool) {
	p, hasPolicy := s.Sims.Policies[sim.ID]
	if hasPolicy {
		if p.MaxOrderQty > 0 && qty > p.MaxOrderQty {
			return fmt.Sprintf("order qty %d exceeds max %d", qty, p.MaxOrderQty), false
		}
	}
	ref := price
	if ref <= 0 {
		if b, ok := sim.Books[symbol]; ok && b.Last > 0 {
			ref = b.Last
		} else {
			return "market order needs a reference price (no last trade)", false
		}
	}
	value := ref * qty
	if hasPolicy && p.MaxNotional > 0 && value > p.MaxNotional {
		return fmt.Sprintf("notional %d exceeds max %d", value, p.MaxNotional), false
	}
	pos := posOf(sim, key, symbol)
	newQty := pos.Qty
	if side == engine.Buy {
		newQty += qty
	} else {
		newQty -= qty
	}
	abs := newQty
	if abs < 0 {
		abs = -abs
	}
	if hasPolicy && p.MaxPos > 0 && abs > p.MaxPos {
		return fmt.Sprintf("position %d lots exceeds max %d", abs, p.MaxPos), false
	}
	// Hard invariant (no policy needed): buys must be covered by cash.
	if side == engine.Buy {
		fee := (value*sim.FeeBps + 5000) / 10000
		floor := int64(0)
		if hasPolicy {
			floor = p.CashFloor
		}
		if sim.Cash[key] < value+fee+floor {
			return fmt.Sprintf("insufficient cash: need %d, have %d", value+fee, sim.Cash[key]), false
		}
	}
	if hasPolicy && p.MaxExposure > 0 {
		var exp int64
		for sym, m := range sim.Pos[key] {
			q := m.Qty
			if q < 0 {
				q = -q
			}
			px := ref
			if sym != symbol {
				if b, ok := sim.Books[sym]; ok && b.Last > 0 {
					px = b.Last
				} else {
					continue
				}
			}
			exp += q * px
		}
		if exp+value > p.MaxExposure {
			return fmt.Sprintf("exposure %d exceeds max %d", exp+value, p.MaxExposure), false
		}
	}
	return "", true
}

// ---- orders ----

func (s *Server) handlePlaceOrder(w http.ResponseWriter, r *http.Request) {
	c := cid(r)
	k, _ := s.key(r)
	var in struct {
		SimID     string `json:"sim_id"`
		Symbol    string `json:"symbol"`
		Side      string `json:"side"`
		Type      string `json:"type"`
		Price     int64  `json:"price_ticks"`
		StopPrice int64  `json:"stop_ticks"`
		Qty       int64  `json:"qty_lots"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.SimID == "" || in.Symbol == "" {
		writeProblem(w, c, 400, "Bad Request", "sim_id + symbol required")
		return
	}
	side := engine.Side(in.Side)
	typ := engine.OrderType(in.Type)
	if side != engine.Buy && side != engine.Sell {
		writeProblem(w, c, 422, "Unprocessable", "side must be buy|sell")
		return
	}
	if typ != engine.Limit && typ != engine.Market && typ != engine.Stop {
		writeProblem(w, c, 422, "Unprocessable", "type must be limit|market|stop")
		return
	}
	if in.Qty <= 0 || in.Qty > 1_000_000_000 {
		writeProblem(w, c, 422, "Unprocessable", "qty_lots must be positive (<= 1e9)")
		return
	}
	if typ == engine.Limit && in.Price <= 0 {
		writeProblem(w, c, 422, "Unprocessable", "limit orders need price_ticks > 0")
		return
	}
	if typ == engine.Stop && in.StopPrice <= 0 {
		writeProblem(w, c, 422, "Unprocessable", "stop orders need stop_ticks > 0")
		return
	}
	if idem := r.Header.Get("Idempotency-Key"); idem != "" {
		s.Sims.Mu.RLock()
		oid, ok := s.Idem[in.SimID+"\x00"+idem]
		s.Sims.Mu.RUnlock()
		if ok {
			if sim, ok2 := s.Sims.Sims[in.SimID]; ok2 {
				if o, ok3 := sim.Orders[oid]; ok3 {
					writeJSON(w, 200, orderView(o), c)
					return
				}
			}
		}
	}
	s.Sims.Mu.Lock()
	defer s.Sims.Mu.Unlock()
	sim, ok := s.Sims.Sims[in.SimID]
	if !ok {
		writeProblem(w, c, 404, "Not Found", "simulation")
		return
	}
	if sim.Status != "open" {
		writeProblem(w, c, 409, "Conflict", "simulation is "+sim.Status)
		return
	}
	if _, ok := sim.Cash[k.ID]; !ok {
		sim.Cash[k.ID] = sim.Cash0
	}
	if reason, allowed := s.riskCheck(sim, k.ID, in.Symbol, side, in.Price, in.Qty); !allowed {
		rej := &store.SimOrder{SimID: sim.ID, KeyID: k.ID, Symbol: in.Symbol}
		rej.Order = engine.Order{ID: newID("ord"), Side: side, Type: typ, Price: in.Price,
			StopPrice: in.StopPrice, Qty: in.Qty, Status: "rejected"}
		sim.Orders[rej.ID] = rej
		s.Store.Log(k.ID, "order.rejected", rej.ID)
		writeProblem(w, c, 422, "Unprocessable", "risk: "+reason)
		return
	}
	ord := &store.SimOrder{SimID: sim.ID, KeyID: k.ID, Symbol: in.Symbol}
	ord.Order = engine.Order{ID: newID("ord"), Side: side, Type: typ, Price: in.Price,
		StopPrice: in.StopPrice, Qty: in.Qty, Status: "open"}
	sim.Orders[ord.ID] = ord // visible to settlement before matching
	s.Sync.Order(r.Context(), ord)
	book := bookOf(sim, in.Symbol)
	if typ == engine.Stop {
		ord.Seq = book.NextSeq()
		book.Stops = append(book.Stops, &ord.Order)
	} else {
		fills := book.Submit(&ord.Order)
		s.settleFills(sim, in.Symbol, fills)
	}
	if idem := r.Header.Get("Idempotency-Key"); idem != "" {
		s.Idem[in.SimID+"\x00"+idem] = ord.ID
	}
	sim.Clock++
	s.Store.Log(k.ID, "order.submit", ord.ID)
	writeJSON(w, 201, orderView(ord), c)
}

func orderView(o *store.SimOrder) map[string]any {
	return map[string]any{"id": o.ID, "sim_id": o.SimID, "symbol": o.Symbol,
		"side": string(o.Side), "type": string(o.Type), "price_ticks": o.Price,
		"stop_ticks": o.StopPrice, "qty_lots": o.Qty, "filled": o.Filled, "status": o.Status}
}

// settleFills posts balanced journal entries for both parties, idempotently.
func (s *Server) settleFills(sim *store.Sim, symbol string, fills []engine.Fill) {
	for _, f := range fills {
		taker := sim.Orders[f.TakerID]
		maker := sim.Orders[f.MakerID]
		parties := []struct {
			key string
			buy bool
		}{{taker.KeyID, f.TakerBuy}, {maker.KeyID, !f.TakerBuy}}
		for _, p := range parties {
			eventID := fmt.Sprintf("%s:%s", fFiller(f.Seq), p.key)
			if sim.Settled[eventID] {
				continue // duplicate event never settles twice
			}
			pos := posOf(sim, p.key, symbol)
			e, realized, err := ledger.ApplyFill(eventID, p.key, symbol, p.buy, f.Price, f.Qty, sim.FeeBps, pos)
			if err != nil {
				continue
			}
			sim.Journal = append(sim.Journal, e)
			sim.Settled[eventID] = true
			_ = realized
			// Cash moves with the journal.
			for _, l := range e.Lines {
				if l.Account == "cash:"+p.key {
					sim.Cash[p.key] += l.Amount
				}
			}
			sim.Fills = append(sim.Fills, store.FillRec{Fill: f, SimID: sim.ID, Symbol: symbol,
				Fee: (f.Price*f.Qty*sim.FeeBps + 5000) / 10000, Realized: realized, EventID: eventID})
			fr := sim.Fills[len(sim.Fills)-1]
			s.Sync.Fill(context.Background(), fr)
			s.Sync.Journal(context.Background(), sim.ID, e)
		}
		sim.Clock++
		sim.EmitFeed("fill", fmt.Sprintf("%d %s %s %d %d", f.Seq, f.TakerID, f.MakerID, f.Price, f.Qty), time.Now().Unix())
		s.Sync.Feed(context.Background(), sim.ID, sim.Feed[len(sim.Feed)-1])
		s.Sync.Sim(context.Background(), sim)
		if taker := sim.Orders[f.TakerID]; taker != nil {
			s.Sync.Order(context.Background(), taker)
		}
		if maker := sim.Orders[f.MakerID]; maker != nil {
			s.Sync.Order(context.Background(), maker)
		}
	}
}

func fFiller(seq int64) string { return fmt.Sprintf("fill-%d", seq) }

func (s *Server) handleCancelOrder(w http.ResponseWriter, r *http.Request) {
	c := cid(r)
	k, _ := s.key(r)
	id := chi.URLParam(r, "id")
	s.Sims.Mu.Lock()
	defer s.Sims.Mu.Unlock()
	for _, sim := range s.Sims.Sims {
		if o, ok := sim.Orders[id]; ok {
			if o.KeyID != k.ID {
				if kk, _ := s.key(r); !isManagerKK(kk, s) {
					writeProblem(w, c, 403, "Forbidden", "not your order")
					return
				}
			}
			book := bookOf(sim, o.Symbol)
			if _, ok := book.Cancel(id); !ok {
				writeProblem(w, c, 409, "Conflict", "order already "+o.Status)
				return
			}
			o.Status = "cancelled"
			sim.EmitFeed("cancel", o.ID, time.Now().Unix())
			s.Store.Log(k.ID, "order.cancel", id)
			writeJSON(w, 200, orderView(o), c)
			return
		}
	}
	writeProblem(w, c, 404, "Not Found", "order")
}

func (s *Server) handleGetOrder(w http.ResponseWriter, r *http.Request) {
	c := cid(r)
	id := chi.URLParam(r, "id")
	s.Sims.Mu.RLock()
	defer s.Sims.Mu.RUnlock()
	for _, sim := range s.Sims.Sims {
		if o, ok := sim.Orders[id]; ok {
			writeJSON(w, 200, orderView(o), c)
			return
		}
	}
	writeProblem(w, c, 404, "Not Found", "order")
}

func (s *Server) handleListOrders(w http.ResponseWriter, r *http.Request) {
	simID := r.URL.Query().Get("sim_id")
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	var out []map[string]any
	s.Sims.Mu.RLock()
	for _, sim := range s.Sims.Sims {
		if simID != "" && sim.ID != simID {
			continue
		}
		for _, o := range sim.Orders {
			out = append(out, orderView(o))
			if len(out) >= limit {
				break
			}
		}
	}
	s.Sims.Mu.RUnlock()
	writeJSON(w, 200, map[string]any{"data": out}, cid(r))
}
