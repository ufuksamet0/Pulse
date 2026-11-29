// Package store (sim): simulations, orders, fills, journal, datasets, risk.
package store

import (
	"sync"
	"time"

	"pulse/api/internal/engine"
	"pulse/api/internal/ledger"
)

// Dataset is an immutable validated market-data version.
type Dataset struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	SHA       string    `json:"sha"`
	Rows      int       `json:"rows"`
	Gaps      int       `json:"gaps"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
}

// MarketEvent is one validated tick.
type MarketEvent struct {
	DatasetID string `json:"dataset_id"`
	Seq       int64  `json:"seq"`
	TS        int64  `json:"ts"`
	Symbol    string `json:"symbol"`
	Price     int64  `json:"price_ticks"`
	Qty       int64  `json:"qty_lots"`
}

// RiskPolicy caps pre-trade exposure. Zero value = unset (no cap) except where noted.
type RiskPolicy struct {
	ID           string `json:"id"`
	SimID        string `json:"sim_id"`
	MaxNotional  int64  `json:"max_notional"`
	MaxPos       int64  `json:"max_pos_lots"`
	MaxOrderQty  int64  `json:"max_order_lots"`
	MaxExposure  int64  `json:"max_exposure"`
	CashFloor    int64  `json:"cash_floor"`
}

// Sim is one isolated simulation: own books, cash, positions, journal.
type Sim struct {
	Feed      []FeedEvent
	FeedSeq   int64
	ID        string
	DatasetID string
	Seed      int64
	Cash0     int64
	FeeBps    int64
	Status    string // open|paused|closed
	Clock     int64
	Books     map[string]*engine.Book
	Cash      map[string]int64
	Pos       map[string]map[string]*ledger.Position
	Journal   []ledger.Entry
	Settled   map[string]bool // event IDs already settled
	Fills     []FillRec
	Orders    map[string]*SimOrder
	Seq       int64
	CreatedAt time.Time
}

// SimOrder binds an engine order to a sim, key and symbol.
type SimOrder struct {
	engine.Order
	SimID  string
	KeyID  string
	Symbol string
}

// FillRec is a persisted fill with economics.
type FillRec struct {
	engine.Fill
	SimID    string
	Symbol   string
	Fee      int64
	Realized int64
	EventID  string
}

// SimStore holds simulations, datasets, events and policies.
type SimStore struct {
	Mu       sync.RWMutex
	Models   map[string]*Model
	Strategies map[string]*Strategy
	Backtests  map[string]*Backtest
	Checkpoints map[string]*Checkpoint
	Sims     map[string]*Sim
	Datasets map[string]*Dataset
	Events   map[string][]MarketEvent // by dataset
	Policies map[string]*RiskPolicy   // by sim
}

// NewSimStore returns an empty sim store.
func NewSimStore() *SimStore {
	return &SimStore{Sims: map[string]*Sim{}, Datasets: map[string]*Dataset{},
		Events: map[string][]MarketEvent{}, Policies: map[string]*RiskPolicy{},
		Strategies: map[string]*Strategy{}, Backtests: map[string]*Backtest{},
		Checkpoints: map[string]*Checkpoint{}, Models: map[string]*Model{}}
}

// FeedEvent is one sequenced streaming fact (fills, cancels, control).
type FeedEvent struct {
	Seq     int64  `json:"seq"`
	Type    string `json:"type"`
	Payload string `json:"payload"`
	At      int64  `json:"at"`
}

// Strategy is a versioned rule configuration.
type Strategy struct {
	ID        string         `json:"id"`
	Name      string         `json:"name"`
	Kind      string         `json:"kind"`
	Params    map[string]float64 `json:"params"`
	Version   int            `json:"version"`
	CreatedAt time.Time      `json:"created_at"`
}

// Backtest is a dataset × strategy run with latency/slippage config.
type Backtest struct {
	ID           string  `json:"id"`
	DatasetID    string  `json:"dataset_id"`
	StrategyID   string  `json:"strategy_id"`
	ModelID      string  `json:"model_id"`
	SimID        string  `json:"sim_id"`
	Seed         int64   `json:"seed"`
	Cash         int64   `json:"cash"`
	FeeBps       int64   `json:"fee_bps"`
	Latency      int     `json:"latency_events"`
	SlippageBps  int64   `json:"slippage_bps"`
	Status       string  `json:"status"`
	Failure      string  `json:"failure"`
	Sharpe       float64 `json:"sharpe"`
	Drawdown     float64 `json:"drawdown"`
	Turnover     float64 `json:"turnover"`
	Fees         int64   `json:"fees"`
	BaselinePnl  int64   `json:"baseline_pnl"`
	StrategyPnl  int64   `json:"strategy_pnl"`
	CreatedAt    time.Time `json:"created_at"`
}

// Checkpoint pins a replay position.
type Checkpoint struct {
	ID        string    `json:"id"`
	SimID     string    `json:"sim_id"`
	Clock     int64     `json:"clock"`
	Hash      string    `json:"hash"`
	Fills     int       `json:"fills"`
	CreatedAt time.Time `json:"created_at"`
}

// EmitFeed appends a sequenced streaming fact.
func (s *Sim) EmitFeed(typ, payload string, at int64) {
	s.FeedSeq++
	s.Feed = append(s.Feed, FeedEvent{Seq: s.FeedSeq, Type: typ, Payload: payload, At: at})
}

// Model is a registry entry: revision, checksum, modality, license, VRAM.
type Model struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Modality  string    `json:"modality"`
	License   string    `json:"license"`
	VramMB    int64     `json:"vram_mb"`
	Status    string    `json:"status"`
	Source    string    `json:"source"`
	Checksum  string    `json:"checksum"`
	CreatedAt time.Time `json:"created_at"`
}
