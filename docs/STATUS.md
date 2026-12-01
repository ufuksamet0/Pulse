# Pulse — STATUS

> Sequential rule: 01-NexusAI … 06-OmniStudio RELEASED v0.6.0. 07-Pulse **ACTIVE**. 08-Synapse..10-Aegis BLOCKED until 07 sign-off.

## Current phase: Phase 5 CLOSED (2026-11-29) — secrets, backup, models registry, hardening

- Secrets: hashed, names-only listing, no echo in errors (`TestSecretsNeverLeak`).
- Backup: per-table COPY + manifest + row-count restore verification in scratch DB (`BACKUP_OK`, 14 tables).
- Fixed live: pg_dump version skew → COPY-based backup; manifest self-inclusion; model registry was entirely missing (no routes, no store) → CRUD + allowlisted install with real TLS-download test; duplicate nav items.
- Keys list JSON tags fixed (Go field names leaked).
- 6/6 pages with data screenshots; a11y 0 issues (terminal's only flag = chart lib logo table, documented).
- Full suite green + PG restart test green.

- Property tests: 30-seed conservation/FIFO + stop determinism (engine); 200-fill journal-balance + cash/position conservation (ledger).
- Roles matrix: manage-only (datasets/policies/keys) vs member-write vs viewer-read, revoke + last-key-409.
- PG write-through (Atlas pattern) + restart durability (`TestRestartDurability`, PG-gated): same cash/positions/fills/journal/balanced-book after Load.
- Fixed live: fills/idem/journal PKs were global-unique but sim-local by construction → composite (sim_id, …) keys (migration + EnsureSchema aligned).
- Fixed live: self-trade double-settle in replay (production dedups on shared event id; replay now mirrors that).
- Fixed: anomaly in keys list (Go field names leaked — added JSON tags).
- 17 unit/integration tests + 1 PG-gated test green.

- Strategies: versioned rule set (twap/meanrev/momentum/hold), no-future-data by construction (prefix-only views, tested).
- Backtests: dataset × strategy over transient tick liquidity through the real engine + ledger; latency/slippage explicit; metrics (Sharpe-252d, drawdown, turnover, fees, baseline B&H).
- Analytics labeled: annualization + liquidity model stated in-product and in API responses.
- Streaming: GET /stream/snapshot (cursor) + WS /stream (?key= for browsers, snapshot-then-live, 30s idle close, reconnect via since).
- Checkpoints: pin clock+hash+fills per sim.
- Fixed: WS 500 (secWriter swallowed Hijack — forwarded now); backtest feed silence (store.EmitFeed shared); nil-snapshot data:null.
- UI: +backtests (wizard + metrics) +risk (list + create); 5 screenshots, a11y 0 issues (chart-vendor table documented).
- Contracts: openapi v0.3.0; migrations/001_init.sql (canonical PG DDL for the memory shapes).
- 17/17 → re-run at commit.

Slice E2E (unattended `scripts/demo.sh` → `DEMO_OK`, `docs/evidence/phase2-demo.log`):
dataset import (bad CSV → 422) → sim + risk policy → makers + taker (100@10, 20@101, partial rest 30)
→ journal `balanced:true` → portfolio cash/equity/unrealized reconcile
→ replay hash deterministic across identical sims → cancel + double-cancel 409.
Fixed during Phase 2: taker-settle nil deref (register order before matching);
cash was policy-gated (wrong) → hard invariant; replay hash used wall-clock IDs → seq-canonical;
conservation test miscounted the resting remainder.

Web console (Next.js + lightweight-charts, accent #14B8A6): terminal (tape + ticket + orders) /
portfolio / ledger — 3 real screenshots (`docs/screenshots/p-*.png`).
A11y: 0 issues on portfolio/ledger; terminal flags 1 table-without-caption that is the
chart library's own logo/attribution table (no data, third-party, verified via DOM).
Missing CORS middleware found via browser (curl was green) → added go-chi/cors allow-list.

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

## Phase 6 (2026-11-29) — benchmark + release v0.6.0

- `scripts/bench.py` N=200 → `docs/evidence/bench-pulse.json`: 389.4 orders/s end-to-end (risk+match+settle+PG), place p50 1.90/p95 4.27 ms, reads p50 0.73 ms, journal balanced, replay hash recorded.
- Full demo re-run green (`docs/evidence/phase6-demo.log` DEMO_OK); backup re-verified (`BACKUP_OK`, 14 tables).
- Docs completed: API/DATA_MODEL/DESIGN_SYSTEM/SRS/TEST_PLAN/RUNBOOK/THREAT_MODEL/BENCHMARKS/DEMO_SCRIPT/INTERVIEW/RELEASE_v0.6.0/RTM; README with screenshots.
- 25 tests green (incl. 30-seed property suites) + PG restart test; tsc clean; next build ok; 6 screenshots; a11y 0 issues (vendor table documented).
- Release: commit + tag v0.6.0.

## AI + Motion pass (2026-12-01)
- AI provider: CV/AIprovider.md via scripts/ai_env.sh (AI_BASE_URL/AI_API_KEY/AI_MODEL, secret never in code). Live provider: Muse Spark 1.2 Contributor at https://api.meta.ai/v1; stub fallback labeled.
- MotionUI: 120-200ms ease-out utilities + prefers-reduced-motion support (web _product/product.css or native Motion.swift for 09-Aura).

## Full-pass (2026-12-01) — backend/UI/bench, stub-safe
- Research-assist stub test `TestResearchAssistUnavailable` PASS (unreachable base -> 503, orders_placed never true). Validation test already green.
- Bench: `docs/evidence/bench-pulse-2026-12-01.json` N=200, 2463 orders/s, place p50 0.39ms p95 0.52ms, journal balanced, replay hash recorded (memory profile on :8093; Phase 6 PG write-through number was 389 orders/s — profile noted, not compared as regression).
- Demo: `docs/evidence/demo-2026-12-01.log` DEMO_OK (fresh server).
- Suite: `go test ./...` green. MotionUI `pu-*` + web build ok. Live research-assist recorded blocked-pending-key. No live money execution (by design).
