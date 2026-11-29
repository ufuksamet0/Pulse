# SRS — Pulse (abridged; full behaviors in code + TEST_PLAN)

F1 keys/roles: bootstrap owner, 4 scopes, reveal-once, hashed; revoke w/ last-key guard.
F2 datasets: CSV validate (header, monotonic ts, positive price/qty, 100k row cap), version sha256, idempotent import, gap count.
F3 risk: pre-trade caps (notional/pos/order/exposure/cash-floor) + hard cash + market-reference rules.
F4 sims: isolated books/cash/positions/journal per sim; pause/resume/step; replay hash (seq-canonical); checkpoints.
F5 orders: limit/market/stop + explicit stop policy; price-time matching, partials, cancel semantics; idempotency keys.
F6 ledger: double-entry balanced postings, avg-cost PnL, idempotent settlement, portfolio with unrealized.
F7 strategies: versioned rules, prefix-only views (no future data).
F8 backtests: transient tick liquidity + latency/slippage, real engine settlement, explicit metrics + assumptions.
F9 streaming: sequenced feed, snapshot cursor, WS snapshot-then-live with ?key= auth.
F10 models: registry + allowlisted https install + checksum verify.
NFR: place p50 ~2 ms; 429+Retry-After; CORS allow-list; WS idle-close 30 s; a11y 0 issues (minus vendor table).
