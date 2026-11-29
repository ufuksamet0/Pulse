# TEST_PLAN — Pulse (all green 2026-11-29; PG-gated restart passes)

- Phase 1 (3): health envelope; bootstrap + roles + hashes; guardrails 429 + body cap.
- Engine (11): FIFO equal price; price priority; market remainder cancel; stop trigger policy + no-trigger-without-last; cancel semantics; quantity conservation; 30-seed conservation property; stop determinism property.
- Ledger (5): balanced buy/sell; avg-cost flip; invalid fill rejection; 200-fill balance + cash/position conservation property.
- HTTPAPI slice (2): E2E (makers+taker+partials+ledger+portfolio+cancel); risk (cash invariant, caps, market-without-reference, idempotency, replay-determinism test, pause gating).
- Phase 3 (5): no-future-data; backtest E2E + metrics + unknown refs; checkpoints; WS snapshot + real WS roundtrip + reconnect-cursor; pause/resume/step validation.
- Phase 4 (2): roles matrix (manage/write/read + revoke + last-key); restart durability (PG: cash/positions/fills/journal/book vs pre-restart).
- Phase 5 (1): secrets-never-leak.
- Strategy (3): twap slices; meanrev bands; unknown kind.
- §08 mapped: FIFO→engine test; partials→conservation; dup settle→idempotency + Settled map; journal→balance tests + property; no-future→strategy test; replay hash→determinism test + demo; insufficient funds→risk test.
- Skipped: none. External boundaries unmocked (real WS, real PG when TEST_DATABASE_URL set, real TLS download in model test).
