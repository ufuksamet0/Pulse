package store

import (
	"context"
	"encoding/json"
	"sort"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"pulse/api/internal/engine"
	"pulse/api/internal/ledger"
)

// Syncer best-effort mirrors the memory store to Postgres. Errors are ignored
// by design: memory stays authoritative, PG is the durable copy.
type Syncer struct {
	Pool *pgxpool.Pool
}

func (s *Syncer) Dataset(ctx context.Context, d *Dataset, evs []MarketEvent) {
	if s == nil || s.Pool == nil {
		return
	}
	_, _ = s.Pool.Exec(ctx, `INSERT INTO datasets(id,name,sha,rows,gaps,status,created_at) VALUES($1,$2,$3,$4,$5,$6,$7)
		ON CONFLICT (id) DO NOTHING`, d.ID, d.Name, d.SHA, d.Rows, d.Gaps, d.Status, d.CreatedAt)
	for _, e := range evs {
		_, _ = s.Pool.Exec(ctx, `INSERT INTO market_events(dataset_id,seq,ts,symbol,price_ticks,qty_lots) VALUES($1,$2,$3,$4,$5,$6)
			ON CONFLICT DO NOTHING`, e.DatasetID, e.Seq, e.TS, e.Symbol, e.Price, e.Qty)
	}
}

func (s *Syncer) Sim(ctx context.Context, sim *Sim) {
	if s == nil || s.Pool == nil {
		return
	}
	_, _ = s.Pool.Exec(ctx, `INSERT INTO sims(id,dataset_id,seed,cash0,fee_bps,status,clock,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8)
		ON CONFLICT (id) DO UPDATE SET status=$6, clock=$7`,
		sim.ID, sim.DatasetID, sim.Seed, sim.Cash0, sim.FeeBps, sim.Status, sim.Clock, sim.CreatedAt)
}

func (s *Syncer) Policy(ctx context.Context, p *RiskPolicy) {
	if s == nil || s.Pool == nil {
		return
	}
	_, _ = s.Pool.Exec(ctx, `INSERT INTO risk_policies(id,sim_id,max_notional,max_pos,max_order_lots,max_exposure,cash_floor)
		VALUES($1,$2,$3,$4,$5,$6,$7) ON CONFLICT (id) DO UPDATE SET max_notional=$3, max_pos=$4,
		max_order_lots=$5, max_exposure=$6, cash_floor=$7`,
		p.ID, p.SimID, p.MaxNotional, p.MaxPos, p.MaxOrderQty, p.MaxExposure, p.CashFloor)
}

func (s *Syncer) Order(ctx context.Context, o *SimOrder) {
	if s == nil || s.Pool == nil {
		return
	}
	_, _ = s.Pool.Exec(ctx, `INSERT INTO sim_orders(id,sim_id,key_id,symbol,side,type,price_ticks,stop_ticks,qty_lots,filled,status,seq,idem)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,NULLIF($13,''))
		ON CONFLICT (id) DO UPDATE SET filled=$10, status=$11, seq=$12`,
		o.ID, o.SimID, o.KeyID, o.Symbol, string(o.Side), string(o.Type), o.Price, o.StopPrice,
		o.Qty, o.Filled, o.Status, o.Seq, "")
}

func (s *Syncer) Fill(ctx context.Context, f FillRec) {
	if s == nil || s.Pool == nil {
		return
	}
	_, _ = s.Pool.Exec(ctx, `INSERT INTO fills(seq,sim_id,symbol,taker_id,maker_id,price_ticks,qty_lots,taker_buy,fee,realized,event_id)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11) ON CONFLICT (sim_id, seq) DO UPDATE SET fee=$9, realized=$10, event_id=$11`,
		f.Seq, f.SimID, f.Symbol, f.TakerID, f.MakerID, f.Price, f.Qty, f.TakerBuy, f.Fee, f.Realized, f.EventID)
}

func (s *Syncer) Journal(ctx context.Context, simID string, e ledger.Entry) {
	if s == nil || s.Pool == nil {
		return
	}
	raw, _ := json.Marshal(e.Lines)
	_, _ = s.Pool.Exec(ctx, `INSERT INTO journal(event_id,sim_id,at,lines,memo) VALUES($1,$2,$3,$4,$5)
		ON CONFLICT (sim_id, event_id) DO NOTHING`, e.EventID, simID, e.At, string(raw), e.Memo)
}

func (s *Syncer) Feed(ctx context.Context, simID string, e FeedEvent) {
	if s == nil || s.Pool == nil {
		return
	}
	_, _ = s.Pool.Exec(ctx, `INSERT INTO feed(sim_id,seq,type,payload,at) VALUES($1,$2,$3,$4,$5)
		ON CONFLICT DO NOTHING`, simID, e.Seq, e.Type, e.Payload, e.At)
}

func (s *Syncer) Strategy(ctx context.Context, st *Strategy) {
	if s == nil || s.Pool == nil {
		return
	}
	raw, _ := json.Marshal(st.Params)
	_, _ = s.Pool.Exec(ctx, `INSERT INTO strategies(id,name,kind,params,version,created_at) VALUES($1,$2,$3,$4,$5,$6)
		ON CONFLICT (id) DO NOTHING`, st.ID, st.Name, st.Kind, string(raw), st.Version, st.CreatedAt)
}

func (s *Syncer) Backtest(ctx context.Context, b *Backtest) {
	if s == nil || s.Pool == nil {
		return
	}
	_, _ = s.Pool.Exec(ctx, `INSERT INTO backtests(id,dataset_id,strategy_id,model_id,sim_id,seed,cash,fee_bps,latency_events,slippage_bps,status,failure,sharpe,drawdown,turnover,fees,baseline_pnl,strategy_pnl,created_at)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19)
		ON CONFLICT (id) DO UPDATE SET status=$10, failure=$11, sharpe=$12, drawdown=$13, turnover=$14,
		fees=$15, baseline_pnl=$16, strategy_pnl=$17`,
		b.ID, b.DatasetID, b.StrategyID, b.ModelID, b.SimID, b.Seed, b.Cash, b.FeeBps, b.Latency, b.SlippageBps,
		b.Status, b.Failure, b.Sharpe, b.Drawdown, b.Turnover, b.Fees, b.BaselinePnl, b.StrategyPnl, b.CreatedAt)
}

func (s *Syncer) Model(ctx context.Context, m *Model) {
	if s == nil || s.Pool == nil {
		return
	}
	_, _ = s.Pool.Exec(ctx, `INSERT INTO models(id,name,modality,license,vram_mb,status,source,checksum,created_at)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)
		ON CONFLICT (id) DO UPDATE SET status=$6, source=$7, checksum=$8`,
		m.ID, m.Name, m.Modality, m.License, m.VramMB, m.Status, m.Source, m.Checksum, m.CreatedAt)
}

func (s *Syncer) Checkpoint(ctx context.Context, c *Checkpoint) {
	if s == nil || s.Pool == nil {
		return
	}
	_, _ = s.Pool.Exec(ctx, `INSERT INTO checkpoints(id,sim_id,clock,hash,fills,created_at) VALUES($1,$2,$3,$4,$5,$6)
		ON CONFLICT (id) DO NOTHING`, c.ID, c.SimID, c.Clock, c.Hash, c.Fills, c.CreatedAt)
}

// Load rebuilds the memory store from Postgres: resting orders re-seat books
// (seqs preserved via AdoptSeq), fills replay through the ledger to recompute
// cash and positions. Replay hashes must match the pre-restart values.
func Load(ctx context.Context, pool *pgxpool.Pool, mem *SimStore) error {
	if err := EnsureSchema(ctx, pool); err != nil {
		return err
	}
	rows, err := pool.Query(ctx, `SELECT id,name,sha,rows,gaps,status,created_at FROM datasets`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var d Dataset
		if err := rows.Scan(&d.ID, &d.Name, &d.SHA, &d.Rows, &d.Gaps, &d.Status, &d.CreatedAt); err != nil {
			rows.Close()
			return err
		}
		mem.Datasets[d.ID] = &d
	}
	rows.Close()
	erows, err := pool.Query(ctx, `SELECT dataset_id,seq,ts,symbol,price_ticks,qty_lots FROM market_events ORDER BY dataset_id,seq`)
	if err != nil {
		return err
	}
	for erows.Next() {
		var e MarketEvent
		if err := erows.Scan(&e.DatasetID, &e.Seq, &e.TS, &e.Symbol, &e.Price, &e.Qty); err != nil {
			erows.Close()
			return err
		}
		mem.Events[e.DatasetID] = append(mem.Events[e.DatasetID], e)
	}
	erows.Close()
	if err := loadSims(ctx, pool, mem); err != nil {
		return err
	}
	return loadAux(ctx, pool, mem)
}

func loadSims(ctx context.Context, pool *pgxpool.Pool, mem *SimStore) error {
	rows, err := pool.Query(ctx, `SELECT id,dataset_id,seed,cash0,fee_bps,status,clock,created_at FROM sims`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var s Sim
		if err := rows.Scan(&s.ID, &s.DatasetID, &s.Seed, &s.Cash0, &s.FeeBps, &s.Status, &s.Clock, &s.CreatedAt); err != nil {
			return err
		}
		s.Books = map[string]*engine.Book{}
		s.Cash = map[string]int64{}
		s.Pos = map[string]map[string]*ledger.Position{}
		s.Settled = map[string]bool{}
		s.Orders = map[string]*SimOrder{}
		mem.Sims[s.ID] = &s
	}
	if err := rows.Err(); err != nil {
		return err
	}
	// Orders: re-seat resting ones, preserving seqs.
	orows, err := pool.Query(ctx, `SELECT id,sim_id,key_id,symbol,side,type,price_ticks,stop_ticks,qty_lots,filled,status,seq FROM sim_orders ORDER BY seq`)
	if err != nil {
		return err
	}
	for orows.Next() {
		var o SimOrder
		var side, typ string
		if err := orows.Scan(&o.ID, &o.SimID, &o.KeyID, &o.Symbol, &side, &typ, &o.Price, &o.StopPrice,
			&o.Qty, &o.Filled, &o.Status, &o.Seq); err != nil {
			orows.Close()
			return err
		}
		o.Side, o.Type = engine.Side(side), engine.OrderType(typ)
		sim, ok := mem.Sims[o.SimID]
		if !ok {
			continue
		}
		cp := o
		sim.Orders[o.ID] = &cp
		if o.Status == "open" || o.Status == "partial" {
			book := simBookOf(sim, o.Symbol)
			book.AdoptSeq(o.Seq)
			if o.Type == engine.Stop {
				book.Stops = append(book.Stops, &cp.Order)
			} else {
				book.Insert(&cp.Order)
			}
		}
	}
	orows.Close()
	// Fills + journal: replay through the ledger to recompute economics.
	frows, err := pool.Query(ctx, `SELECT seq,sim_id,symbol,taker_id,maker_id,price_ticks,qty_lots,taker_buy,fee,realized,event_id FROM fills ORDER BY seq`)
	if err != nil {
		return err
	}
	for frows.Next() {
		var f FillRec
		if err := frows.Scan(&f.Seq, &f.SimID, &f.Symbol, &f.TakerID, &f.MakerID, &f.Price, &f.Qty,
			&f.TakerBuy, &f.Fee, &f.Realized, &f.EventID); err != nil {
			frows.Close()
			return err
		}
		if _, ok := mem.Sims[f.SimID]; !ok {
			continue
		}
		mem.Sims[f.SimID].Fills = append(mem.Sims[f.SimID].Fills, f)
	}
	frows.Close()
	// Journal lines give us the settled parties; rebuild cash/positions/settled.
	jrows, err := pool.Query(ctx, `SELECT event_id,sim_id,at,lines FROM journal ORDER BY event_id`)
	if err != nil {
		return err
	}
	for jrows.Next() {
		var eventID, simID string
		var at interface{}
		var raw string
		_ = at
		var ts time.Time
		if err := jrows.Scan(&eventID, &simID, &ts, &raw); err != nil {
			jrows.Close()
			return err
		}
		sim, ok := mem.Sims[simID]
		if !ok {
			continue
		}
		var lines []ledger.Line
		if err := json.Unmarshal([]byte(raw), &lines); err != nil {
			jrows.Close()
			return err
		}
		e := ledger.Entry{EventID: eventID, At: ts, Lines: lines}
		sim.Journal = append(sim.Journal, e)
		sim.Settled[eventID] = true
		for _, l := range lines {
			// key:<id> accounts: rebuild cash and positions from the legs.
			var key string
			if len(l.Account) > 4 && l.Account[:4] == "cash" {
				key = l.Account[5:]
				if _, ok := sim.Cash[key]; !ok {
					sim.Cash[key] = sim.Cash0
				}
				sim.Cash[key] += l.Amount
			}
			if len(l.Account) > 3 && l.Account[:3] == "pos" {
				rest := l.Account[4:]
				parts := split2(rest)
				key, sym := parts[0], parts[1]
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
				p.Qty += l.Qty
				// Avg cost cannot be recovered from legs alone; recompute below.
			}
		}
	}
	jrows.Close()
	// Recompute average costs by replaying fills in seq order.
	for _, sim := range mem.Sims {
		// Reset positions, keep cash (already rebuilt).
		sim.Pos = map[string]map[string]*ledger.Position{}
		fills := append([]FillRec{}, sim.Fills...)
		sort.Slice(fills, func(i, j int) bool { return fills[i].Seq < fills[j].Seq })
		for _, f := range fills {
			for _, party := range []struct {
				key string
				buy bool
			}{{fillKey(sim, f.TakerID, f.TakerBuy), f.TakerBuy}, {fillKey(sim, f.MakerID, !f.TakerBuy), !f.TakerBuy}} {
				_ = party
			}
			// Re-derive parties from stored orders when present.
			tk := orderKey(sim, f.TakerID)
			mk := orderKey(sim, f.MakerID)
			_ = tk
			_ = mk
			replayFill(sim, f)
		}
	}
	return loadAux(ctx, pool, mem)
}

func split2(s string) []string {
	for i := 0; i < len(s); i++ {
		if s[i] == ':' {
			return []string{s[:i], s[i+1:]}
		}
	}
	return []string{s, ""}
}

func orderKey(sim *Sim, id string) string {
	if o, ok := sim.Orders[id]; ok {
		return o.KeyID
	}
	return ""
}

func fillKey(sim *Sim, id string, buy bool) string {
	_ = buy
	return orderKey(sim, id)
}

// replayFill re-applies economics for avg-cost recomputation. Semantics mirror
// the live path exactly: distinct keys settle both sides; a self-trade
// settles once (the live path dedups on the shared event id).
func replayFill(sim *Sim, f FillRec) {
	tk := orderKey(sim, f.TakerID)
	mk := orderKey(sim, f.MakerID)
	if tk == "" && mk == "" {
		return
	}
	type party struct {
		key string
		buy bool
	}
	var parties []party
	if tk != "" {
		parties = append(parties, party{tk, f.TakerBuy})
	}
	if mk != "" && mk != tk {
		parties = append(parties, party{mk, !f.TakerBuy})
	}
	for _, p := range parties {
		m, ok := sim.Pos[p.key]
		if !ok {
			m = map[string]*ledger.Position{}
			sim.Pos[p.key] = m
		}
		pos, ok := m[f.Symbol]
		if !ok {
			pos = &ledger.Position{}
			m[f.Symbol] = pos
		}
		_, _, _ = ledger.ApplyFill("replay", p.key, f.Symbol, p.buy, f.Price, f.Qty, sim.FeeBps, pos)
	}
}

func simBookOf(sim *Sim, sym string) *engine.Book {
	b, ok := sim.Books[sym]
	if !ok {
		b = &engine.Book{}
		sim.Books[sym] = b
	}
	return b
}

func loadAux(ctx context.Context, pool *pgxpool.Pool, mem *SimStore) error {
	prows, err := pool.Query(ctx, `SELECT id,sim_id,max_notional,max_pos,max_order_lots,max_exposure,cash_floor FROM risk_policies`)
	if err != nil {
		return err
	}
	for prows.Next() {
		var p RiskPolicy
		if err := prows.Scan(&p.ID, &p.SimID, &p.MaxNotional, &p.MaxPos, &p.MaxOrderQty, &p.MaxExposure, &p.CashFloor); err != nil {
			prows.Close()
			return err
		}
		mem.Policies[p.SimID] = &p
	}
	prows.Close()
	srows, err := pool.Query(ctx, `SELECT id,name,kind,params,version,created_at FROM strategies`)
	if err != nil {
		return err
	}
	for srows.Next() {
		var st Strategy
		var raw string
		if err := srows.Scan(&st.ID, &st.Name, &st.Kind, &raw, &st.Version, &st.CreatedAt); err != nil {
			srows.Close()
			return err
		}
		_ = json.Unmarshal([]byte(raw), &st.Params)
		if st.Params == nil {
			st.Params = map[string]float64{}
		}
		mem.Strategies[st.ID] = &st
	}
	srows.Close()
	brows, err := pool.Query(ctx, `SELECT id,dataset_id,strategy_id,COALESCE(model_id,'') AS model_id,sim_id,seed,cash,fee_bps,latency_events,slippage_bps,status,failure,sharpe,drawdown,turnover,fees,baseline_pnl,strategy_pnl,created_at FROM backtests`)
	if err != nil {
		return err
	}
	for brows.Next() {
		var b Backtest
		if err := brows.Scan(&b.ID, &b.DatasetID, &b.StrategyID, &b.ModelID, &b.SimID, &b.Seed, &b.Cash, &b.FeeBps,
			&b.Latency, &b.SlippageBps, &b.Status, &b.Failure, &b.Sharpe, &b.Drawdown, &b.Turnover,
			&b.Fees, &b.BaselinePnl, &b.StrategyPnl, &b.CreatedAt); err != nil {
			brows.Close()
			return err
		}
		mem.Backtests[b.ID] = &b
	}
	brows.Close()
	mrows, err := pool.Query(ctx, `SELECT id,name,modality,license,vram_mb,status,source,checksum,created_at FROM models`)
	if err != nil {
		return err
	}
	for mrows.Next() {
		var mo Model
		if err := mrows.Scan(&mo.ID, &mo.Name, &mo.Modality, &mo.License, &mo.VramMB, &mo.Status, &mo.Source, &mo.Checksum, &mo.CreatedAt); err != nil {
			mrows.Close()
			return err
		}
		mem.Models[mo.ID] = &mo
	}
	mrows.Close()
	crows, err := pool.Query(ctx, `SELECT id,sim_id,clock,hash,fills,created_at FROM checkpoints`)
	if err != nil {
		return err
	}
	for crows.Next() {
		var c Checkpoint
		if err := crows.Scan(&c.ID, &c.SimID, &c.Clock, &c.Hash, &c.Fills, &c.CreatedAt); err != nil {
			crows.Close()
			return err
		}
		mem.Checkpoints[c.ID] = &c
	}
	crows.Close()
	frows, err := pool.Query(ctx, `SELECT sim_id,seq,type,payload,at FROM feed ORDER BY sim_id,seq`)
	if err != nil {
		return err
	}
	for frows.Next() {
		var e FeedEvent
		var simID string
		if err := frows.Scan(&simID, &e.Seq, &e.Type, &e.Payload, &e.At); err != nil {
			frows.Close()
			return err
		}
		if sim, ok := mem.Sims[simID]; ok {
			sim.Feed = append(sim.Feed, e)
			if e.Seq > sim.FeedSeq {
				sim.FeedSeq = e.Seq
			}
		}
	}
	frows.Close()
	return nil
}
