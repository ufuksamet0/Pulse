package store

import "pulse/api/internal/engine"

// RestoreRuntime reconnects pointers lost by serialization and restores private
// book clocks from canonical orders/fills before the next matching operation.
func RestoreRuntime(state *SimStore) {
	for _, sim := range state.Sims {
		for symbol, book := range sim.Books {
			seq := int64(0)
			for _, order := range sim.Orders {
				if order.Symbol == symbol && order.Seq > seq {
					seq = order.Seq
				}
			}
			for _, fill := range sim.Fills {
				if fill.Symbol == symbol && fill.Seq > seq {
					seq = fill.Seq
				}
			}
			lists := [][]*engine.Order{book.Bids, book.Asks, book.Stops}
			for _, list := range lists {
				for i, order := range list {
					if canonical := sim.Orders[order.ID]; canonical != nil {
						list[i] = &canonical.Order
					}
				}
			}
			book.AdoptSeq(seq)
		}
	}
}
