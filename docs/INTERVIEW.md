# Interview Q bank — Pulse

1. Why integers for everything? (Floats drift; money in minor units, prices in ticks, lots — conservation properties are exact and testable. Avg cost uses integer division with documented rounding.)
2. How does price-time priority work? (Per-side sorted books, FIFO at equal price via ascending seq; taker matches best-first; partials reinsert in order. Covered by engine unit + 30-seed property tests.)
3. Self-trades: why doesn't the position double-count? (Journal dedups on the shared event id; replay mirrors that semantic exactly — verified by the restart test comparing pre/post positions.)
4. How was the restart bug found? (Composite PKs: fill seqs are sim-local, so a global PK collided across sims; journal needed (sim_id, event_id). The PG test caught reserved-RAM-style drift as missing positions.)
5. Replay hash excludes wall-clock how? (Canonical form uses engine seqs only; order IDs embed timestamps so they're excluded — twin sims produce identical hashes.)
6. Market order with no reference price? (Explicit 422 — a market order needs a last trade; no silent mid-price invention.)
7. No-future-data: enforced or promised? (Enforced: the loop passes only the event prefix; a test asserts prefix-fed and full-fed strategies decide identically.)
8. WS auth without headers? (Browsers can't set WS headers → `?key=` param, same validation. The secWriter Hijack bug (500 on upgrade) was caught by the first live WS test.)
9. What is honestly unverified? (Rust engine, Timescale, NATS, live feeds, concurrent-load soak, multi-GB datasets.)
