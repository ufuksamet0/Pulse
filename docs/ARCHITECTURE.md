# ARCHITECTURE — Pulse
```mermaid
flowchart LR
  UI[Next.js + Lightweight Charts] --> API[Go chi :8093]
  API --> DATA[CSV import → validate → versioned datasets]
  API --> RISK[risk pre-trade checks]
  RISK --> ENG[matching engine: int ticks/lots, price-time, partials, stops]
  ENG --> LED[double-entry ledger + idempotent settle]
  ENG --> REPLAY[virtual clock + seed + hash]
  REPLAY --> STRAT[rule strategies, latency/slippage, no-future-data]
  STRAT --> ANALYT[drawdown/returns/turnover/fees/Sharpe]
  ENG --> STREAM[WS sequenced updates + snapshot/cursor]
  API --> MEM[(memory live)] -.-> PG[(Postgres advanced)]
```
Trust: internet → API (keys/scopes, rate limit, body cap) → engine (pure integer math, no floats for money) → SQLite-less memory + PG write-through → WS clients (read-only keys allowed).
Tradeoffs: Go engine vs Rust (determinism and auditability now; Rust port queued behind Engine interface); in-memory book vs Timescale (single-symbol slice); WS vs NATS (no broker needed); integer ticks vs decimals (no float drift, tick size per instrument).
Money: integer minor units everywhere; prices integer ticks; qty integer lots; fees integer (basis points, round-half-up, documented).
