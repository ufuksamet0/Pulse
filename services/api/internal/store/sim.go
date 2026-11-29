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
	Sims     map[string]*Sim
	Datasets map[string]*Dataset
	Events   map[string][]MarketEvent // by dataset
	Policies map[string]*RiskPolicy   // by sim
}

// NewSimStore returns an empty sim store.
func NewSimStore() *SimStore {
	return &SimStore{Sims: map[string]*Sim{}, Datasets: map[string]*Dataset{},
		Events: map[string][]MarketEvent{}, Policies: map[string]*RiskPolicy{}}
}
