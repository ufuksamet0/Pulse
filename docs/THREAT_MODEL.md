# THREAT_MODEL — Pulse

| Area | Threat | Control |
|---|---|---|
| Identity | key theft, escalation | hashed reveal-once keys, 4 roles, server-side checks, audit |
| Money math | float drift, overflow | int64 minor units/ticks/lots only; checked arithmetic; reject > max |
| Settlement | double-settle on retry | event-id dedup (UNIQUE), idempotent POST /sim/orders via Idempotency-Key |
| Market data | out-of-order/gap injection | seq + timestamp monotonic checks, gap report, version hash |
| Strategy | future-data leak | cursor-capped history (as-of time enforced, tested) |
| WS | flood, stale reads | per-key rate limit, heartbeat, snapshot+cursor resync |
| Uploads | CSV bombs | MIME/size caps, row cap, bounded parse |
| Supply chain | dep confusion | pinned go.mod, lockfile |
| Misuse | live trading belief | every fill labeled synthetic; no broker code paths exist |

No compliance claims. Retention: datasets immutable; runs/journals append-only; accounts closable, never deleted.
