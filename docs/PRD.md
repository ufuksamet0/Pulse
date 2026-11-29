# PRD — Pulse

Deterministic financial market simulation and research engine for technical evaluators. **No live money execution.** Central workflow (<3 min, no paid creds): import synthetic CSV dataset → define risk limits → submit orders → watch price-time matching + partial fills → cancel → inspect balanced ledger + portfolio → run a seeded backtest → compare metrics → replay with identical hash.

Non-goals: real broker connectivity, real market data, Rust engine (queued), HFT throughput claims, investment advice. All fills/prices are synthetic and labeled.
