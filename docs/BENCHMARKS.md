# BENCHMARKS — Pulse

Provenance: Apple M2/8 GB, macOS 27.2, go1.27.4 darwin/arm64, PG 17 shared dev instance.
Raw file: `docs/evidence/bench-pulse.json` (`scripts/bench.py`, sequential, 0 rate-limit retries).

## Order path (N=200, end-to-end: risk + match + settle + PG write-through)

| metric | value |
|---|---|
| Throughput | **389.4 orders/sec** |
| place p50 | **1.90 ms** |
| place p95 | 4.27 ms |
| place p99 | 5.27 ms |
| read (sim/ledger) p50 | 0.73 ms |

## Correctness at load

Journal `balanced: true` after all 200 orders; replay hash recorded (`sha256:f759…`).
Fills are synthetic; throughput reflects matching + ledger + PG round-trips on one host.

## Not measured

Concurrent writers (sequential bench), multi-symbol books at scale, WS fan-out under load, TimescaleDB (queued), networked clients (localhost only).
