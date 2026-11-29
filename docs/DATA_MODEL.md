# DATA_MODEL — Pulse (memory live; PG mirrors via write-through)

- `api_keys(id, prefix, key_hash, role, scopes, revoked, created_at)` — sha256, reveal-once.
- `audit(id, at, actor, action, ref)` — append-only.
- `datasets(id, name, sha, rows, gaps, status, created_at)` + `market_events(dataset_id, seq, ts, symbol, price_ticks, qty_lots)` PK(dataset, seq).
- `risk_policies(id, sim_id, max_notional, max_pos, max_order_lots, max_exposure, cash_floor)`.
- `sims(id, dataset_id, seed, cash0, fee_bps, status, clock, created_at)`.
- `sim_orders(id, sim_id, key_id, symbol, side, type, price_ticks, stop_ticks, qty_lots, filled, status, seq, idem NULL, UNIQUE(sim_id, idem))`.
- `fills(sim_id, seq, symbol, taker_id, maker_id, price_ticks, qty_lots, taker_buy, fee, realized, event_id)` PK(sim_id, seq).
- `journal(sim_id, event_id, at, lines JSON, memo)` PK(sim_id, event_id); lines sum to zero per entry.
- `feed(sim_id, seq, type, payload, at)` PK(sim_id, seq).
- `strategies(id, name, kind, params JSON, version, created_at)`.
- `models(id, name, modality, license, vram_mb, status, source, checksum, created_at)`.
- `backtests(id, dataset_id, strategy_id, model_id, sim_id, seed, cash, fee_bps, latency, slippage, status, failure, sharpe, drawdown, turnover, fees, baseline/strategy pnl, created_at)`.
- `checkpoints(id, sim_id, clock, hash, fills, created_at)`.
- Runtime-only: books (rebuilt from resting orders), cash/positions (replayed from journal), FeedSeq.
- `migrations/001_init.sql` is generated from `internal/store/persist.go` EnsureSchema — single source of truth.
