package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"pulse/api/internal/backtest"
	"pulse/api/internal/engine"
	"pulse/api/internal/ledger"
	"pulse/api/internal/store"
	"pulse/api/internal/strategy"
)

// ---- strategies ----

func (s *Server) handleCreateStrategy(w http.ResponseWriter, r *http.Request) {
	c := cid(r)
	var in struct {
		Name   string             `json:"name"`
		Kind   string             `json:"kind"`
		Params map[string]float64 `json:"params"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Name == "" {
		writeProblem(w, c, 400, "Bad Request", "name required")
		return
	}
	if _, ok := strategy.Builtins[in.Kind]; !ok {
		kinds := make([]string, 0, len(strategy.Builtins))
		for k := range strategy.Builtins {
			kinds = append(kinds, k)
		}
		sort.Strings(kinds)
		writeProblem(w, c, 422, "Unprocessable", fmt.Sprintf("unknown kind %q (available: %s)", in.Kind, kinds))
		return
	}
	if in.Params == nil {
		in.Params = map[string]float64{}
	}
	st := &store.Strategy{ID: newID("strat"), Name: in.Name, Kind: in.Kind,
		Params: in.Params, Version: 1, CreatedAt: time.Now().UTC()}
	s.Sims.Mu.Lock()
	s.Sims.Strategies[st.ID] = st
	s.Sims.Mu.Unlock()
	s.Sync.Strategy(r.Context(), st)
	s.Store.Log(s.actorOf(r), "strategy.create", st.ID)
	writeJSON(w, 201, st, c)
}

func (s *Server) handleListStrategies(w http.ResponseWriter, r *http.Request) {
	out := []store.Strategy{}
	s.Sims.Mu.RLock()
	for _, st := range s.Sims.Strategies {
		out = append(out, *st)
	}
	s.Sims.Mu.RUnlock()
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	writeJSON(w, 200, map[string]any{"data": out}, cid(r))
}

// ---- backtests ----

func (s *Server) handleCreateBacktest(w http.ResponseWriter, r *http.Request) {
	c := cid(r)
	var in struct {
		DatasetID   string `json:"dataset_id"`
		StrategyID  string `json:"strategy_id"`
		ModelID     string `json:"model_id"`
		Cash        int64  `json:"cash"`
		Seed        int64  `json:"seed"`
		FeeBps      int64  `json:"fee_bps"`
		Latency     int    `json:"latency_events"`
		SlippageBps int64  `json:"slippage_bps"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.DatasetID == "" || in.StrategyID == "" {
		writeProblem(w, c, 400, "Bad Request", "dataset_id + strategy_id required")
		return
	}
	if in.Cash <= 0 || in.Cash > 1_000_000_000_000 {
		writeProblem(w, c, 422, "Unprocessable", "cash must be positive minor units (<= 1e12)")
		return
	}
	if in.Latency < 0 || in.Latency > 100 {
		writeProblem(w, c, 422, "Unprocessable", "latency_events must be 0..100")
		return
	}
	if in.SlippageBps < 0 || in.SlippageBps > 10000 {
		writeProblem(w, c, 422, "Unprocessable", "slippage_bps must be 0..10000")
		return
	}
	s.Sims.Mu.Lock()
	defer s.Sims.Mu.Unlock()
	if _, ok := s.Sims.Datasets[in.DatasetID]; !ok {
		writeProblem(w, c, 404, "Not Found", "dataset")
		return
	}
	if _, ok := s.Sims.Strategies[in.StrategyID]; !ok {
		writeProblem(w, c, 404, "Not Found", "strategy")
		return
	}
	var modelLicense string
	if in.ModelID != "" {
		m, ok := s.Sims.Models[in.ModelID]
		if !ok {
			writeProblem(w, c, 404, "Not Found", "model")
			return
		}
		modelLicense = m.License
	}
	bt := &store.Backtest{ID: newID("bt"), DatasetID: in.DatasetID, StrategyID: in.StrategyID,
		ModelID: in.ModelID, Seed: in.Seed, Cash: in.Cash, FeeBps: in.FeeBps, Latency: in.Latency,
		SlippageBps: in.SlippageBps, Status: "running", CreatedAt: time.Now().UTC()}
	if modelLicense != "" {
		s.Store.Log(s.actorOf(r), "backtest.model", modelLicense)
	}
	// The backtest owns a real sim: ledger/portfolio/replay endpoints work on it.
	sim := &store.Sim{ID: "sim_" + bt.ID, DatasetID: in.DatasetID, Seed: in.Seed,
		Cash0: in.Cash, FeeBps: in.FeeBps, Status: "open",
		Books: map[string]*engine.Book{}, Cash: map[string]int64{},
		Pos: map[string]map[string]*ledger.Position{}, Settled: map[string]bool{},
		Orders: map[string]*store.SimOrder{}, CreatedAt: time.Now().UTC()}
	bt.SimID = sim.ID
	s.Sims.Sims[sim.ID] = sim
	s.Sims.Backtests[bt.ID] = bt
	if err := backtest.Run(s.Sims, bt); err != nil {
		bt.Status = "failed"
		bt.Failure = err.Error()
		s.Sync.Backtest(r.Context(), bt)
		writeProblem(w, c, 422, "Unprocessable", err.Error())
		return
	}
	btsim := s.Sims.Sims[bt.SimID]
	s.Sync.Sim(r.Context(), btsim)
	for i := range btsim.Fills {
		s.Sync.Fill(r.Context(), btsim.Fills[i])
	}
	for _, e := range btsim.Journal {
		s.Sync.Journal(r.Context(), btsim.ID, e)
	}
	for _, e := range btsim.Feed {
		s.Sync.Feed(r.Context(), btsim.ID, e)
	}
	for _, o := range btsim.Orders {
		s.Sync.Order(r.Context(), o)
	}
	s.Sync.Backtest(r.Context(), bt)
	s.Store.Log(s.actorOf(r), "backtest.run", bt.ID)
	writeJSON(w, 201, bt, c)
}

func (s *Server) handleGetBacktest(w http.ResponseWriter, r *http.Request) {
	c := cid(r)
	id := chi.URLParam(r, "id")
	s.Sims.Mu.RLock()
	bt, ok := s.Sims.Backtests[id]
	s.Sims.Mu.RUnlock()
	if !ok {
		writeProblem(w, c, 404, "Not Found", "backtest")
		return
	}
	writeJSON(w, 200, bt, c)
}

func (s *Server) handleBacktestMetrics(w http.ResponseWriter, r *http.Request) {
	c := cid(r)
	id := chi.URLParam(r, "id")
	s.Sims.Mu.RLock()
	bt, ok := s.Sims.Backtests[id]
	s.Sims.Mu.RUnlock()
	if !ok {
		writeProblem(w, c, 404, "Not Found", "backtest")
		return
	}
	if bt.Status != "succeeded" {
		writeProblem(w, c, 409, "Conflict", "backtest is "+bt.Status)
		return
	}
	modelLicense := ""
	if bt.ModelID != "" {
		if m, ok := s.Sims.Models[bt.ModelID]; ok {
			modelLicense = m.License
		}
	}
	writeJSON(w, 200, map[string]any{
		"backtest_id": id, "sharpe_252d": bt.Sharpe, "max_drawdown": bt.Drawdown,
		"turnover": bt.Turnover, "fees": bt.Fees,
		"strategy_pnl": bt.StrategyPnl, "baseline_bnh_pnl": bt.BaselinePnl,
		"model_license": modelLicense,
		"annualization": "per-event returns treated as daily × sqrt(252) — explicit assumption",
		"liquidity_model": "transient tick liquidity, slippage-adjusted — synthetic, not a live market",
	}, c)
}

// ---- checkpoints ----

func (s *Server) handleCreateCheckpoint(w http.ResponseWriter, r *http.Request) {
	c := cid(r)
	id := chi.URLParam(r, "id")
	s.Sims.Mu.Lock()
	defer s.Sims.Mu.Unlock()
	sim, ok := s.Sims.Sims[id]
	if !ok {
		writeProblem(w, c, 404, "Not Found", "simulation")
		return
	}
	cp := &store.Checkpoint{ID: newID("chk"), SimID: id, Clock: sim.Clock,
		Hash: replayHash(sim), Fills: len(sim.Fills), CreatedAt: time.Now().UTC()}
	s.Sims.Checkpoints[cp.ID] = cp
	writeJSON(w, 201, cp, c)
}

func (s *Server) handleListCheckpoints(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var out []store.Checkpoint
	s.Sims.Mu.RLock()
	for _, cp := range s.Sims.Checkpoints {
		if cp.SimID == id {
			out = append(out, *cp)
		}
	}
	s.Sims.Mu.RUnlock()
	if out == nil {
		out = []store.Checkpoint{}
	}
	writeJSON(w, 200, map[string]any{"data": out}, cid(r))
}

// ---- streaming: snapshot + WS ----

func (s *Server) handleStreamSnapshot(w http.ResponseWriter, r *http.Request) {
	c := cid(r)
	simID := r.URL.Query().Get("sim_id")
	cursor, _ := strconv.ParseInt(r.URL.Query().Get("cursor"), 10, 64)
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	s.Sims.Mu.RLock()
	sim, ok := s.Sims.Sims[simID]
	s.Sims.Mu.RUnlock()
	if !ok {
		writeProblem(w, c, 404, "Not Found", "simulation (sim_id required)")
		return
	}
	var out []store.FeedEvent
	for _, e := range sim.Feed {
		if e.Seq > cursor {
			out = append(out, e)
			if len(out) >= limit {
				break
			}
		}
	}
	if out == nil {
		out = []store.FeedEvent{}
	}
	next := cursor
	if len(out) > 0 {
		next = out[len(out)-1].Seq
	}
	writeJSON(w, 200, map[string]any{"data": out, "next_cursor": next}, c)
}

