# Pulse — deterministic financial market simulation and research engine (no live money)

Integer ticks/lots, price-time matching, double-entry ledger, seeded replay, rule strategies, WS streaming. Go API + Next.js.

## Quick start

```bash
cd services/api
go build ./... && go test ./...
ADDR=:8093 go run .
curl -s localhost:8093/healthz
```

First `POST /keys` bootstraps the owner (reveal-once). See `docs/STATUS.md` for scope and honest limits.
