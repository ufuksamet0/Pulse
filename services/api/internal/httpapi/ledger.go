package httpapi

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"time"

	"github.com/go-chi/chi/v5"

	"pulse/api/internal/store"
)

// ---- risk policies ----

func (s *Server) handleCreatePolicy(w http.ResponseWriter, r *http.Request) {
	c := cid(r)
	var in struct {
		SimID        string `json:"sim_id"`
		MaxNotional  int64  `json:"max_notional"`
		MaxPos       int64  `json:"max_pos_lots"`
		MaxOrderQty  int64  `json:"max_order_lots"`
		MaxExposure  int64  `json:"max_exposure"`
		CashFloor    int64  `json:"cash_floor"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.SimID == "" {
		writeProblem(w, c, 400, "Bad Request", "sim_id required")
		return
	}
	for _, v := range []int64{in.MaxNotional, in.MaxPos, in.MaxOrderQty, in.MaxExposure, in.CashFloor} {
		if v < 0 || v > 1_000_000_000_000_000 {
			writeProblem(w, c, 422, "Unprocessable", "caps must be 0..1e15 (0 = unset)")
			return
		}
	}
	s.Sims.Mu.Lock()
	if _, ok := s.Sims.Sims[in.SimID]; !ok {
		s.Sims.Mu.Unlock()
		writeProblem(w, c, 404, "Not Found", "simulation")
		return
	}
	p := &store.RiskPolicy{ID: newID("risk"), SimID: in.SimID, MaxNotional: in.MaxNotional,
		MaxPos: in.MaxPos, MaxOrderQty: in.MaxOrderQty, MaxExposure: in.MaxExposure, CashFloor: in.CashFloor}
	s.Sims.Policies[in.SimID] = p
	s.Sims.Mu.Unlock()
	s.Sync.Policy(r.Context(), p)
	s.Store.Log(s.actorOf(r), "risk.policy", p.ID)
	writeJSON(w, 201, p, c)
}

func (s *Server) handleListPolicies(w http.ResponseWriter, r *http.Request) {
	simID := r.URL.Query().Get("sim_id")
	var out []store.RiskPolicy
	s.Sims.Mu.RLock()
	for _, p := range s.Sims.Policies {
		if simID == "" || p.SimID == simID {
			out = append(out, *p)
		}
	}
	s.Sims.Mu.RUnlock()
	writeJSON(w, 200, map[string]any{"data": out}, cid(r))
}

// ---- sim read + control + replay ----

func (s *Server) handleGetSim(w http.ResponseWriter, r *http.Request) {
	c := cid(r)
	id := chi.URLParam(r, "id")
	s.Sims.Mu.RLock()
	sim, ok := s.Sims.Sims[id]
	s.Sims.Mu.RUnlock()
	if !ok {
		writeProblem(w, c, 404, "Not Found", "simulation")
		return
	}
	books := map[string]any{}
	for sym, b := range sim.Books {
		books[sym] = map[string]any{"last": b.Last, "bids": len(b.Bids), "asks": len(b.Asks), "stops": len(b.Stops)}
	}
	writeJSON(w, 200, map[string]any{"id": sim.ID, "status": sim.Status, "clock": sim.Clock,
		"seed": sim.Seed, "cash0": sim.Cash0, "fee_bps": sim.FeeBps, "books": books,
		"orders": len(sim.Orders), "fills": len(sim.Fills), "journal": len(sim.Journal)}, c)
}

func (s *Server) handleSimControl(w http.ResponseWriter, r *http.Request) {
	c := cid(r)
	id := chi.URLParam(r, "id")
	var in struct {
		Action string `json:"action"`
		N      int64  `json:"n"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeProblem(w, c, 400, "Bad Request", "invalid JSON")
		return
	}
	s.Sims.Mu.Lock()
	defer s.Sims.Mu.Unlock()
	sim, ok := s.Sims.Sims[id]
	if !ok {
		writeProblem(w, c, 404, "Not Found", "simulation")
		return
	}
	switch in.Action {
	case "pause":
		if sim.Status != "open" {
			writeProblem(w, c, 409, "Conflict", "simulation is "+sim.Status)
			return
		}
		sim.Status = "paused"
	case "resume":
		if sim.Status != "paused" {
			writeProblem(w, c, 409, "Conflict", "simulation is "+sim.Status)
			return
		}
		sim.Status = "open"
	case "step":
		if in.N <= 0 || in.N > 1000000 {
			writeProblem(w, c, 422, "Unprocessable", "n must be 1..1000000")
			return
		}
		sim.Clock += in.N
	default:
		writeProblem(w, c, 422, "Unprocessable", "action must be pause|resume|step")
		return
	}
	s.Sync.Sim(r.Context(), sim)
	writeJSON(w, 200, map[string]any{"id": sim.ID, "status": sim.Status, "clock": sim.Clock}, c)
}

// replayHash is the canonical digest of the immutable event sequence. It uses
// engine sequence numbers (deterministic per script), never wall-clock IDs,
// so identical scripts on identical seeds produce identical hashes.
func replayHash(sim *store.Sim) string {
	h := sha256.New()
	fmt.Fprintf(h, "seed=%d\n", sim.Seed)
	type rec struct {
		seq  int64
		line string
	}
	seqOf := func(id string) int64 {
		if o, ok := sim.Orders[id]; ok {
			return o.Seq
		}
		return -1
	}
	var recs []rec
	for _, f := range sim.Fills {
		recs = append(recs, rec{f.Seq, fmt.Sprintf("fill %d %d %d %d %d %d",
			f.Seq, seqOf(f.TakerID), seqOf(f.MakerID), f.Price, f.Qty, boolInt(f.TakerBuy))})
	}
	for _, o := range sim.Orders {
		if o.Status == "cancelled" {
			recs = append(recs, rec{o.Seq, fmt.Sprintf("cancel %d", o.Seq)})
		}
	}
	sort.Slice(recs, func(i, j int) bool { return recs[i].seq < recs[j].seq })
	for _, r := range recs {
		h.Write([]byte(r.line + "\n"))
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil))
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (s *Server) handleReplay(w http.ResponseWriter, r *http.Request) {
	c := cid(r)
	id := chi.URLParam(r, "id")
	s.Sims.Mu.RLock()
	sim, ok := s.Sims.Sims[id]
	s.Sims.Mu.RUnlock()
	if !ok {
		writeProblem(w, c, 404, "Not Found", "simulation")
		return
	}
	writeJSON(w, 200, map[string]any{"sim_id": id, "hash": replayHash(sim),
		"fills": len(sim.Fills), "clock": sim.Clock}, c)
}

// ---- ledger + portfolio ----

func (s *Server) handleLedger(w http.ResponseWriter, r *http.Request) {
	c := cid(r)
	simID := r.URL.Query().Get("sim_id")
	s.Sims.Mu.RLock()
	sim, ok := s.Sims.Sims[simID]
	s.Sims.Mu.RUnlock()
	if !ok {
		writeProblem(w, c, 404, "Not Found", "simulation (sim_id required)")
		return
	}
	type line struct {
		Account string `json:"account"`
		Amount  int64  `json:"amount"`
		Qty     int64  `json:"qty"`
	}
	var out []map[string]any
	var balanced = true
	for _, e := range sim.Journal {
		var sum int64
		ls := make([]line, 0, len(e.Lines))
		for _, l := range e.Lines {
			sum += l.Amount
			ls = append(ls, line{l.Account, l.Amount, l.Qty})
		}
		if sum != 0 {
			balanced = false
		}
		out = append(out, map[string]any{"event_id": e.EventID, "at": e.At, "lines": ls})
	}
	writeJSON(w, 200, map[string]any{"data": out, "balanced": balanced, "count": len(out)}, c)
}

func (s *Server) handlePortfolio(w http.ResponseWriter, r *http.Request) {
	c := cid(r)
	k, _ := s.key(r)
	simID := r.URL.Query().Get("sim_id")
	s.Sims.Mu.RLock()
	sim, ok := s.Sims.Sims[simID]
	s.Sims.Mu.RUnlock()
	if !ok {
		writeProblem(w, c, 404, "Not Found", "simulation (sim_id required)")
		return
	}
	cash := sim.Cash[k.ID]
	if _, ok := sim.Cash[k.ID]; !ok {
		cash = sim.Cash0 // never traded: full starting cash
	}
	type pos struct {
		Symbol   string `json:"symbol"`
		Qty      int64  `json:"qty_lots"`
		AvgPrice int64  `json:"avg_ticks"`
		Last     int64  `json:"last_ticks"`
		Value    int64  `json:"value"`
		PnL      int64  `json:"unrealized_pnl"`
	}
	var positions []pos
	var equity = cash
	for sym, m := range sim.Pos[k.ID] {
		last := int64(0)
		if b, ok := sim.Books[sym]; ok {
			last = b.Last
		}
		v := m.Qty * last
		u := (last - m.AvgPrice) * m.Qty
		if m.Qty < 0 {
			u = (m.AvgPrice - last) * (-m.Qty)
		}
		positions = append(positions, pos{sym, m.Qty, m.AvgPrice, last, v, u})
		equity += v
	}
	if positions == nil {
		positions = []pos{}
	}
	var realized int64
	for _, f := range sim.Fills {
		// realized is attributed per fill; sum both sides would double count —
		// count only fills where this key participated (either side).
		taker := sim.Orders[f.TakerID]
		maker := sim.Orders[f.MakerID]
		if taker != nil && taker.KeyID == k.ID || maker != nil && maker.KeyID == k.ID {
			realized += f.Realized
		}
	}
	writeJSON(w, 200, map[string]any{"cash": cash, "equity": equity, "positions": positions,
		"realized_pnl": realized,
		"note": "synthetic fills; no live money"}, c)
}


func (s *Server) handleListSims(w http.ResponseWriter, r *http.Request) {
	type row struct {
		ID        string `json:"id"`
		Status    string `json:"status"`
		Clock     int64  `json:"clock"`
		Seed      int64  `json:"seed"`
		Orders    int    `json:"orders"`
		Fills     int    `json:"fills"`
		CreatedAt string `json:"created_at"`
	}
	var out []row
	s.Sims.Mu.RLock()
	for _, sim := range s.Sims.Sims {
		out = append(out, row{sim.ID, sim.Status, sim.Clock, sim.Seed, len(sim.Orders), len(sim.Fills), sim.CreatedAt.Format(time.RFC3339)})
	}
	s.Sims.Mu.RUnlock()
	if out == nil {
		out = []row{}
	}
	writeJSON(w, 200, map[string]any{"data": out}, cid(r))
}
