# RUNBOOK — Pulse

## Run
`cd services/api && go run .` (memory). Advanced: `DATABASE_URL=… go run .` (PG write-through + load; `pg load ok` in logs). Compose: `infra/docker-compose.yml`.

## First key
`POST /keys` once → store the reveal. Rotate: create new, `DELETE /keys/{id}` old (last-key protected 409).

## Triage
- 401/403/429/413: as documented. 422 risk: reason names the breached cap.
- 409 order: already terminal; pause a sim before maintenance, resume after.
- 503 install: allowlist/source failure — details name the cause.
- WS drops: reconnect with `?since=<last seq>`; snapshot fills gaps.
- Restart with PG: books rebuild from resting orders, economics replayed — verify via replay hash.

## Backup/restore
`RESTORE_TEST=1 OUT=… bash scripts/backup.sh` → CSV bundle + manifest → scratch-DB restore → row-count match → `BACKUP_OK`.
Note: pg_dump 16 cannot dump server 17 — COPY-based backup is used instead (documented, version-independent).

## Retention
Datasets immutable; sims append-only; journals never rewritten. No delete endpoints for market data (by design).
