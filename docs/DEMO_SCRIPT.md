# Demo script — Pulse (90 seconds)

Unattended: `BASE_URL=http://localhost:8093 ATLAS_KEY=… bash scripts/demo.sh` → `DEMO_OK`
(`docs/evidence/phase6-demo.log`). Prereq: API on :8093 (PG optional). No paid creds, no live money.

| t | Action | Expected |
|---|---|---|
| 0–10s | Health + key; import synthetic CSV dataset | versioned, gaps counted; bad CSV → 422 |
| 10–20s | Simulation + risk policy | `open`; policy stored |
| 20–35s | **Core:** two makers + taker | 100@100 + 20@101 filled, 30 resting partial |
| 35–50s | **Challenge:** over-cash order | 422 insufficient funds (hard invariant, no policy needed) |
| 50–60s | Ledger + portfolio | `balanced:true`; cash/equity/unrealized reconcile |
| 60–70s | **Failure/recovery:** replay hash on twin sims | identical hashes |
| 70–80s | Cancel + double-cancel | `cancelled`, then 409 |
| 80–90s | Strategies + backtest + metrics + checkpoint + stream snapshot | Sharpe/DD/turnover/fees + `acl` n/a; `type:fill` events |

Screens: `docs/screenshots/p-*.png` (6 pages, real data, a11y 0 issues except documented chart-vendor table).
