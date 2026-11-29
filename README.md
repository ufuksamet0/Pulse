# Pulse — deterministic financial market simulation and research engine (no live money)

Integer ticks and lots, price-time matching, double-entry ledger, seeded replay with identical hashes, rule strategies that cannot see the future, backtests with explicit metrics, sequenced WS streaming. Go API + Next.js + Lightweight Charts.

![Terminal](docs/screenshots/p-terminal.png)
![Portfolio](docs/screenshots/p-portfolio.png)

## Quick start (<3 min)

```bash
cd services/api
go build ./... && go test ./...
ADDR=:8093 go run .
# new terminal:
KEY=$(curl -sf -X POST localhost:8093/keys -d '{"name":"demo"}' | python3 -c "import sys,json;print(json.load(sys.stdin)['api_key'])")
BASE_URL=http://localhost:8093 ATLAS_KEY="$KEY" bash /Users/ufuksamet/Desktop/CV/07-Pulse/scripts/demo.sh  # DEMO_OK
# web console:
cd apps/web && NEXT_PUBLIC_API=http://localhost:8093 npx next start -p 3000
# advanced (PG write-through):
DATABASE_URL="postgresql://user:pass@host:5432/db?sslmode=disable" go run .
```

Demo: dataset → sim + risk → makers + taker → ledger/portfolio → replay determinism → cancel → strategies → backtest + metrics → checkpoint → stream.
Evidence: `docs/evidence/phase6-demo.log`, `bench-pulse.json`, `pulse-backup.tgz`; screenshots `docs/screenshots/p-*.png`.

## Roles

owner/admin: manage; member: write; viewer: read. First POST /keys bootstraps owner (reveal-once, hashed); DELETE revokes (last-key 409).

## Profiles

- Minimal: in-memory store (restart loses state — labeled).
- Advanced: PG write-through + load (`DATABASE_URL`); COPY-based backup verified against scratch DB.

## Honest limits

Synthetic fills and transient tick liquidity — not a live market; no Rust engine, Timescale, NATS, live feeds; single process; no demo video (script + log instead).
