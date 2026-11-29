# Pulse — STATUS

> Sequential rule: 01-NexusAI … 06-OmniStudio RELEASED v0.6.0. 07-Pulse **ACTIVE**. 08-Synapse..10-Aegis BLOCKED until 07 sign-off.

## Current phase: Phase 0 (2026-11-29)

Spec: `07-pulse.md` (122 lines, authoritative). **No live money execution — simulation and research only.**

## Environment (actual)

- Go 1.27.4 darwin/arm64, chi router, pgx (Atlas-proven versions).
- Postgres 17 at `127.0.0.1:55443` (`atlas/atlas_dev_only/atlasdb`, shared dev instance) — no TimescaleDB.
- Node v26.5.0 / npm — Next.js + lightweight-charts (real charts, real data).
- NOT available: Rust matching engine build (cargo present? queued — Go engine first), NATS JetStream server, TimescaleDB, live market data feeds, Polars (strategy runner in Go for the slice; Python/Polars queued).

## Scope cut (vertical slice first, <3 min, no paid creds, no real money)

1. Market data: CSV import (synthetic fixtures), timestamp/sequence/gap validation, immutable dataset version (sha256).
2. Matching engine (Go, integer ticks/lots): price-time priority, deterministic seq, partial fills, limit+market, explicit stop-trigger policy, cancel.
3. Risk: pre-trade cash/position/size/exposure limits → reject before matching.
4. Ledger: double-entry balanced postings, fees, realized PnL (avg cost), idempotent settlement (event dedup).
5. Replay: virtual clock, seed, pause/resume/step, immutable event order, replay hash (same seed+events = same hash).
6. Strategies/backtests: versioned rule strategies (TWAP/mean-reversion on synthetic data), latency+slippage config, no-future-data enforcement.
7. Analytics: drawdown, returns, turnover, fees, Sharpe (explicit 252d annualization), baseline compare.
8. Streaming: WS sequenced book/trade updates + snapshot/cursor reconnect (NATS queued).

## Architecture (modular monolith first)

Go `services/api` (chi): routers per module, `internal/engine` (matching, integer math), `internal/ledger`, `internal/replay`, `internal/strategy`, `internal/stream` (WS hub + SSE fallback); in-memory live store + PG write-through/load (Atlas pattern). Rust engine = queued behind the `Engine` interface; Timescale/NATS/Python-Polars = queued.

## Capability matrix (Phase 0)

| Capability | Status |
|---|---|
| CSV import + validation + versioning | implement |
| Go matching engine (price-time, partials, stops, cancel) | implement |
| Risk pre-trade limits | implement |
| Double-entry ledger + idempotent settle | implement |
| Replay hash + pause/resume/step | implement |
| Rule strategies + backtests + metrics | implement |
| WS streaming + snapshot/cursor | implement |
| Rust engine / Timescale / NATS / Polars / live feeds | queued, typed/labeled |

## Next step

Phase 1: scaffold (Go module, chi, config, keys+roles, memory store + PG, pytest-equivalent `go test`, CI, Dockerfiles, base docs) with clean build+test.
