# RTM — Pulse (§04 → impl → test → status)
| Datasets + versioning | datasets.go | bad-CSV/gap/idempotent tests (demo asserts) | verified |
| Risk pre-trade + cash hard | sim.go riskCheck | over-cash/policy/market-ref tests | verified |
| Matching engine (int) | engine.go | FIFO/priority/partials/stops/cancel/property tests | verified |
| Ledger + portfolio | ledger.go + ApplyFill | balanced/avg-cost/flip/conservation tests | verified |
| Replay hash + checkpoints | replayHash + routes | twin-sim determinism test + demo | verified |
| Orders + cancel + idem | sim.go routes | slice/cancel/409/idem tests | verified |
| Strategies (no-future) | strategy/ | prefix-identity test | verified |
| Backtests + metrics | backtest.go + routes | E2E + metrics + license tests | verified |
| WS streaming | stream.go | snapshot + live WS + reconnect tests | verified |
| Models + install | models.go | CRUD + allowlist + real-TLS-download tests | verified |
| Keys/roles/guardrails/secrets | server.go + auth | bootstrap/roles/revoke/leak tests | verified |
| PG durability | persist+sync.go | restart test (PG-gated) | verified |
| Backup/restore | backup.sh (COPY) | scratch-DB row-count match | verified |
| Web console (6 pages) | apps/web | tsc/build + 6 shots + a11y 0 issues* | verified |
| Bench | bench.py | 389 orders/s, journal balanced | verified |
| Rust/Timescale/NATS/live feeds | — | — | unverified, queued |
*terminal flags only the chart vendor's logo table (no data).
