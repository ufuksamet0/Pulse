# Release v0.6.0 — Pulse (2026-11-29)

Deterministic market simulation: integer matching, balanced ledger, seeded replay, rule strategies, backtests, WS streaming. Go + chi + SQLite-shape memory + PG; Next.js + Lightweight Charts. No live money — no broker code exists.

## Verify

- `cd services/api && go build/vet/test ./...` → all green (engine incl. 30-seed properties, ledger conservation, httpapi incl. WS roundtrip, strategy, PG-gated restart).
- `BASE_URL=… ATLAS_KEY=… bash scripts/demo.sh` → `DEMO_OK` (replay hash deterministic, journal balanced).
- `scripts/bench.py` N=200 → 389.4 orders/sec end-to-end, place p50 1.90 ms, journal balanced.
- `scripts/backup.sh` with `RESTORE_TEST=1` → `BACKUP_OK` (14 tables, row counts match in scratch DB).
- Web: `tsc` clean, `next build` ok, 6 real screenshots, a11y 0 issues (except documented chart-vendor table).

## Deploy

Minimal: `cd services/api && go run .` (memory). Advanced: `DATABASE_URL=… go run .` (PG write-through + load) or `infra/docker-compose.yml` (api + postgres:17).

## Honest limits

Deterministic demo adapters? No — real engine, synthetic liquidity. No Rust engine, Timescale, NATS, live data, concurrent soak; single-process rate limit; no demo video.

## Case study / resume

Problem: strategy research needs a trustworthy simulator before any capital is involved. Architecture: Go modular monolith, integer matching engine, double-entry ledger, virtual-clock replay, rule strategies with no-future-data guarantee, WS streaming. Tradeoffs: Go vs Rust (auditability now), in-memory+PG vs Timescale (single-symbol slice), extractive-style explicit metrics over black-box analytics. Results: measured above. Limits as stated.
Resume bullet: "Built deterministic market simulator (Go + Next.js): integer-tick price-time matching, double-entry ledger, seeded replay with identical hashes, backtests with Sharpe/drawdown, WS streaming; verified by 25+ tests incl. property tests + PG restart durability, 389 orders/sec end-to-end."
