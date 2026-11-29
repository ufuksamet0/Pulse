// Package engine: deterministic integer matching engine.
//
// Money: int64 minor units. Prices: int64 ticks. Quantities: int64 lots.
// No floats anywhere near money. Price-time priority, FIFO at equal price,
// deterministic sequence numbers, partial fills, explicit stop policy.
package engine

import (
	"sort"
)

// Side of an order.
type Side string

const (
	Buy  Side = "buy"
	Sell Side = "sell"
)

// OrderType classifies execution behavior.
type OrderType string

const (
	Limit  OrderType = "limit"
	Market OrderType = "market"
	Stop   OrderType = "stop" // stop-market: triggers into a market order
)

// Order is a single resting or incoming order.
type Order struct {
	ID        string
	Seq       int64
	Side      Side
	Type      OrderType
	Price     int64 // limit price ticks (limit) — market ignores
	StopPrice int64 // stop trigger ticks (stop)
	Qty       int64 // lots
	Filled    int64 // lots
	Status    string
}

// Remaining lots.
func (o *Order) Open() int64 { return o.Qty - o.Filled }

// Fill records one match between taker and maker.
type Fill struct {
	Seq      int64
	TakerID  string
	MakerID  string
	Price    int64 // execution ticks (maker price)
	Qty      int64 // lots
	TakerBuy bool
}

// Book is one instrument's limit order book plus stop queue.
type Book struct {
	Bids  []*Order // descending price, ascending seq
	Asks  []*Order // ascending price, ascending seq
	Stops []*Order // unevaluated stop orders
	Last  int64    // last trade ticks (0 = none yet)
	seq   int64
}

// NextSeq mints the next deterministic sequence number.
func (b *Book) NextSeq() int64 {
	b.seq++
	return b.seq
}

// AdoptSeq advances the book clock past a restored sequence number (load path).
func (b *Book) AdoptSeq(n int64) {
	if n > b.seq {
		b.seq = n
	}
}

func sortBook(b *Book) {
	sort.SliceStable(b.Bids, func(i, j int) bool {
		if b.Bids[i].Price != b.Bids[j].Price {
			return b.Bids[i].Price > b.Bids[j].Price
		}
		return b.Bids[i].Seq < b.Bids[j].Seq
	})
	sort.SliceStable(b.Asks, func(i, j int) bool {
		if b.Asks[i].Price != b.Asks[j].Price {
			return b.Asks[i].Price < b.Asks[j].Price
		}
		return b.Asks[i].Seq < b.Asks[j].Seq
	})
}

// Insert rests a limit order on the book.
func (b *Book) Insert(o *Order) {
	if o.Side == Buy {
		b.Bids = append(b.Bids, o)
	} else {
		b.Asks = append(b.Asks, o)
	}
	o.Status = statusOf(o)
	sortBook(b)
}

func statusOf(o *Order) string {
	switch {
	case o.Filled >= o.Qty:
		return "filled"
	case o.Filled > 0:
		return "partial"
	default:
		return "open"
	}
}

// opposite returns the resting side for a taker.
func (b *Book) opposite(side Side) []*Order {
	if side == Buy {
		return b.Asks
	}
	return b.Bids
}

// limitOK reports whether a resting price is acceptable to the taker.
func limitOK(side Side, takerPrice, restPrice int64) bool {
	if side == Buy {
		return restPrice <= takerPrice
	}
	return restPrice >= takerPrice
}

// Submit matches a taker order against the book. Rested remainder stays on
// the book for limit orders; market remainder is cancelled. Returns fills.
func (b *Book) Submit(taker *Order) []Fill {
	taker.Seq = b.NextSeq()
	var fills []Fill
	rest := b.opposite(taker.Side)
	kept := rest[:0]
	for _, maker := range rest {
		if taker.Open() == 0 {
			kept = append(kept, maker)
			continue
		}
		if taker.Type == Limit && !limitOK(taker.Side, taker.Price, maker.Price) {
			kept = append(kept, maker)
			continue
		}
		q := min64(taker.Open(), maker.Open())
		if q <= 0 {
			kept = append(kept, maker)
			continue
		}
		f := Fill{Seq: b.NextSeq(), TakerID: taker.ID, MakerID: maker.ID,
			Price: maker.Price, Qty: q, TakerBuy: taker.Side == Buy}
		fills = append(fills, f)
		taker.Filled += q
		maker.Filled += q
		maker.Status = statusOf(maker)
		b.Last = maker.Price
		if maker.Open() > 0 {
			kept = append(kept, maker)
		}
	}
	if taker.Side == Buy {
		b.Asks = kept
	} else {
		b.Bids = kept
	}
	taker.Status = statusOf(taker)
	if taker.Type == Market && taker.Open() > 0 {
		taker.Status = "cancelled" // remainder cannot rest
	}
	if taker.Type == Limit && taker.Open() > 0 {
		b.Insert(taker)
	}
	// Stops evaluate against the new last price; triggered stops become takers.
	b.evalStops(&fills)
	return fills
}

// evalStops triggers stop orders per the explicit policy and executes them as
// market takers in sequence order. Policy: buy stop triggers when last >=
// stop; sell stop when last <= stop. No last price → no trigger.
func (b *Book) evalStops(fills *[]Fill) {
	if b.Last == 0 {
		return
	}
	var pending []*Order
	rest := b.Stops[:0]
	for _, s := range b.Stops {
		trig := (s.Side == Buy && b.Last >= s.StopPrice) || (s.Side == Sell && b.Last <= s.StopPrice)
		if trig {
			pending = append(pending, s)
		} else {
			rest = append(rest, s)
		}
	}
	b.Stops = rest
	sort.SliceStable(pending, func(i, j int) bool { return pending[i].Seq < pending[j].Seq })
	for _, s := range pending {
		market := &Order{ID: s.ID, Side: s.Side, Type: Market, Qty: s.Qty, Filled: s.Filled}
		sub := b.Submit(market)
		*fills = append(*fills, sub...)
		s.Filled = market.Filled
		s.Status = market.Status
	}
}

// Cancel removes an open order. Filled/cancelled orders conflict.
func (b *Book) Cancel(id string) (*Order, bool) {
	for _, side := range []*[]*Order{&b.Bids, &b.Asks, &b.Stops} {
		for i, o := range *side {
			if o.ID == id {
				if o.Status == "filled" || o.Status == "cancelled" {
					return nil, false
				}
				*side = append((*side)[:i], (*side)[i+1:]...)
				o.Status = "cancelled"
				return o, true
			}
		}
	}
	return nil, false
}

func min64(a, b int64) int64 {
	if a < b {
		return a
	}
	return b
}
