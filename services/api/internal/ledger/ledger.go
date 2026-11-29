// Package ledger: double-entry balanced postings, avg-cost PnL, idempotent settle.
package ledger

import (
	"fmt"
	"time"
)

// Posting is one balanced journal line set per fill event. Amounts in minor
// units; quantities in lots. Every entry balances to zero by construction.
type Entry struct {
	EventID string // settlement idempotency key (UNIQUE)
	At      time.Time
	Lines   []Line
	Memo    string
}

// Line is a debit (positive) or credit (negative) posting.
type Line struct {
	Account string // e.g. "cash:KEY", "pos:KEY:SYM", "fee", "pnl"
	Amount  int64  // minor units, signed
	Qty     int64  // lots, signed (positions only)
}

// Balanced reports whether debits equal credits.
func (e Entry) Balanced() bool {
	var sum int64
	for _, l := range e.Lines {
		sum += l.Amount
	}
	return sum == 0
}

// Position tracks average cost for realized PnL.
type Position struct {
	Qty      int64 // signed lots
	AvgPrice int64 // ticks, average cost of the held side
}

// ApplyFill settles one fill into the ledger. feeBps: integer basis points,
// rounded half-up. Returns the journal entry (balanced) plus realized PnL.
func ApplyFill(eventID, key, symbol string, buy bool, price, qty int64, feeBps int64, pos *Position) (Entry, int64, error) {
	if qty <= 0 || price < 0 {
		return Entry{}, 0, fmt.Errorf("invalid fill qty/price")
	}
	value := price * qty
	fee := (value*feeBps + 5000) / 10000
	e := Entry{EventID: eventID, At: time.Now().UTC()}
	var realized int64
	if buy {
		e.Lines = []Line{
			{Account: "pos:" + key + ":" + symbol, Amount: value, Qty: qty},
			{Account: "fee", Amount: fee},
			{Account: "cash:" + key, Amount: -(value + fee)},
		}
		// Average cost update on the long side; short cover realizes.
		if pos.Qty >= 0 {
			total := pos.Qty + qty
			if total > 0 {
				pos.AvgPrice = (pos.AvgPrice*pos.Qty + price*qty) / total
			}
			pos.Qty = total
		} else {
			closeQ := min64(-pos.Qty, qty)
			realized = (pos.AvgPrice - price) * closeQ // short: profit when price fell
			pos.Qty += qty
			if pos.Qty > 0 {
				pos.AvgPrice = price // flipped long at fill price
			}
			if pos.Qty == 0 {
				pos.AvgPrice = 0
			}
		}
	} else {
		e.Lines = []Line{
			{Account: "cash:" + key, Amount: value - fee},
			{Account: "fee", Amount: fee},
			{Account: "pos:" + key + ":" + symbol, Amount: -value, Qty: -qty},
		}
		if pos.Qty <= 0 {
			total := pos.Qty - qty
			if total < 0 {
				pos.AvgPrice = (pos.AvgPrice*(-pos.Qty) + price*qty) / (-total)
			}
			pos.Qty = total
		} else {
			closeQ := min64(pos.Qty, qty)
			realized = (price - pos.AvgPrice) * closeQ
			pos.Qty -= qty
			if pos.Qty < 0 {
				pos.AvgPrice = price
			}
			if pos.Qty == 0 {
				pos.AvgPrice = 0
			}
		}
	}
	if !e.Balanced() {
		return Entry{}, 0, fmt.Errorf("unbalanced entry (bug)")
	}
	return e, realized, nil
}

func min64(a, b int64) int64 {
	if a < b {
		return a
	}
	return b
}
