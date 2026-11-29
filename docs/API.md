# API — Pulse (:8093, problem-details + X-Request-ID)
| Method/Path | Auth | Codes |
|---|---|---|
| GET /healthz /readyz /metrics | anon / anon / read | 200 |
| POST /keys bootstrap→owner; GET /keys (prefixes); DELETE /keys/{id} (last-key 409) | manage | 201/200/401/403/404/409/422 |
| POST /datasets (CSV validate + version); GET /datasets; GET /market/events?dataset_id=&cursor= | manage / read | 201/400/404/413/422 |
| POST /risk/policies; GET /risk/policies?sim_id= | manage / read | 201/400/404/422 |
| POST /simulations; GET /simulations; GET /simulations/{id} | write / read | 201/400/404/422 |
| POST /simulations/{id}/control (pause\|resume\|step) | write | 200/404/409/422 |
| GET /simulations/{id}/replay (canonical hash) | read | 200/404 |
| POST /simulations/{id}/checkpoints; GET …/checkpoints | write / read | 201/404 |
| POST /sim/orders (Idempotency-Key); GET /sim/orders; GET|DELETE /sim/orders/{id} | write / read | 200/201/400/404/409/422 |
| GET /ledger?sim_id= (balanced flag); GET /portfolio?sim_id= | read | 200/404 |
| POST /strategies; GET /strategies | write / read | 201/400/404/422 |
| POST /backtests; GET /backtests/{id}; GET /backtests/{id}/metrics | write / read | 201/404/409/422 |
| POST /models; GET /models; GET /models/{id} | manage / read | 201/400/404/422 |
| POST /models/{id}/install (allowlisted https + checksum) | manage | 200/400/404/422/502 |
| GET /stream/snapshot?sim_id=&cursor=; WS /stream?sim_id=&since=&key= | read (key query for WS) | 200/101/401/404 |
Machine contract: `packages/contracts/openapi.yaml`. Errors: `{type,title,status,detail,instance}` + `X-Request-ID`; 429 carries `Retry-After: 60`.
