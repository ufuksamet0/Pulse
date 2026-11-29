// Package store (persist): Postgres write-through + load, mirroring the memory shapes.
//
// Every mutation best-effort syncs; load rebuilds books by re-inserting resting
// orders and replays fills through the ledger to recompute cash/positions.
// Replay hashes must match across restarts (covered by TestRestartDurability).
package store

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Pool opens the shared dev database.
func Pool(ctx context.Context, url string) (*pgxpool.Pool, error) {
	return pgxpool.New(ctx, url)
}

// EnsureSchema creates tables idempotently (mirrors migrations/001_init.sql).
func EnsureSchema(ctx context.Context, db *pgxpool.Pool) error {
	_, err := db.Exec(ctx, `
CREATE TABLE IF NOT EXISTS api_keys(id TEXT PRIMARY KEY, prefix TEXT NOT NULL, key_hash TEXT NOT NULL, role TEXT NOT NULL, scopes TEXT NOT NULL DEFAULT '', revoked BOOLEAN NOT NULL DEFAULT FALSE, created_at TIMESTAMPTZ NOT NULL);
CREATE TABLE IF NOT EXISTS audit(id BIGSERIAL PRIMARY KEY, at TIMESTAMPTZ NOT NULL, actor TEXT NOT NULL DEFAULT '', action TEXT NOT NULL, ref TEXT NOT NULL DEFAULT '');
CREATE TABLE IF NOT EXISTS datasets(id TEXT PRIMARY KEY, name TEXT NOT NULL, sha TEXT NOT NULL, rows INT NOT NULL, gaps INT NOT NULL, status TEXT NOT NULL, created_at TIMESTAMPTZ NOT NULL);
CREATE TABLE IF NOT EXISTS market_events(dataset_id TEXT NOT NULL, seq BIGINT NOT NULL, ts BIGINT NOT NULL, symbol TEXT NOT NULL, price_ticks BIGINT NOT NULL, qty_lots BIGINT NOT NULL, PRIMARY KEY(dataset_id, seq));
CREATE TABLE IF NOT EXISTS risk_policies(id TEXT PRIMARY KEY, sim_id TEXT NOT NULL, max_notional BIGINT NOT NULL, max_pos BIGINT NOT NULL, max_order_lots BIGINT NOT NULL, max_exposure BIGINT NOT NULL, cash_floor BIGINT NOT NULL);
CREATE TABLE IF NOT EXISTS sims(id TEXT PRIMARY KEY, dataset_id TEXT NOT NULL DEFAULT '', seed BIGINT NOT NULL, cash0 BIGINT NOT NULL, fee_bps BIGINT NOT NULL, status TEXT NOT NULL, clock BIGINT NOT NULL, created_at TIMESTAMPTZ NOT NULL);
CREATE TABLE IF NOT EXISTS sim_orders(id TEXT PRIMARY KEY, sim_id TEXT NOT NULL, key_id TEXT NOT NULL, symbol TEXT NOT NULL, side TEXT NOT NULL, type TEXT NOT NULL, price_ticks BIGINT NOT NULL, stop_ticks BIGINT NOT NULL DEFAULT 0, qty_lots BIGINT NOT NULL, filled BIGINT NOT NULL DEFAULT 0, status TEXT NOT NULL, seq BIGINT NOT NULL DEFAULT 0, idem TEXT, UNIQUE(sim_id, idem));
CREATE TABLE IF NOT EXISTS fills(seq BIGINT NOT NULL, sim_id TEXT NOT NULL, symbol TEXT NOT NULL, taker_id TEXT NOT NULL, maker_id TEXT NOT NULL, price_ticks BIGINT NOT NULL, qty_lots BIGINT NOT NULL, taker_buy BOOLEAN NOT NULL, fee BIGINT NOT NULL DEFAULT 0, realized BIGINT NOT NULL DEFAULT 0, event_id TEXT NOT NULL DEFAULT '', PRIMARY KEY(sim_id, seq));
CREATE TABLE IF NOT EXISTS journal(event_id TEXT NOT NULL, sim_id TEXT NOT NULL, at TIMESTAMPTZ NOT NULL, lines JSONB NOT NULL, memo TEXT NOT NULL DEFAULT '', PRIMARY KEY(sim_id, event_id));
CREATE TABLE IF NOT EXISTS models(id TEXT PRIMARY KEY, name TEXT NOT NULL, modality TEXT NOT NULL, license TEXT NOT NULL DEFAULT '', vram_mb BIGINT NOT NULL DEFAULT 0, status TEXT NOT NULL, source TEXT NOT NULL DEFAULT '', checksum TEXT NOT NULL DEFAULT '', created_at TIMESTAMPTZ NOT NULL);
CREATE TABLE IF NOT EXISTS feed(sim_id TEXT NOT NULL, seq BIGINT NOT NULL, type TEXT NOT NULL, payload TEXT NOT NULL, at BIGINT NOT NULL, PRIMARY KEY(sim_id, seq));
CREATE TABLE IF NOT EXISTS strategies(id TEXT PRIMARY KEY, name TEXT NOT NULL, kind TEXT NOT NULL, params JSONB NOT NULL, version INT NOT NULL, created_at TIMESTAMPTZ NOT NULL);
CREATE TABLE IF NOT EXISTS backtests(id TEXT PRIMARY KEY, dataset_id TEXT NOT NULL, strategy_id TEXT NOT NULL, sim_id TEXT NOT NULL, seed BIGINT NOT NULL, cash BIGINT NOT NULL, fee_bps BIGINT NOT NULL, latency_events INT NOT NULL, slippage_bps BIGINT NOT NULL, status TEXT NOT NULL, failure TEXT NOT NULL DEFAULT '', sharpe DOUBLE PRECISION, drawdown DOUBLE PRECISION, turnover DOUBLE PRECISION, fees BIGINT, baseline_pnl BIGINT, strategy_pnl BIGINT, created_at TIMESTAMPTZ NOT NULL);
CREATE TABLE IF NOT EXISTS checkpoints(id TEXT PRIMARY KEY, sim_id TEXT NOT NULL, clock BIGINT NOT NULL, hash TEXT NOT NULL, fills INT NOT NULL, created_at TIMESTAMPTZ NOT NULL);
ALTER TABLE backtests ADD COLUMN IF NOT EXISTS model_id TEXT NOT NULL DEFAULT '';
`)
	return err
}
