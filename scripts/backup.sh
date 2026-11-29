#!/bin/bash
# Pulse backup: per-table COPY (CSV) + manifest with row counts + sha256.
# COPY is version-independent (pg_dump 16 cannot dump server 17).
# Restore test rebuilds tables from migrations/001_init.sql in a scratch DB
# and verifies every row count matches live.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
PGHOST="${PGHOST:-127.0.0.1}"
PGPORT="${PGPORT:-55443}"
PGUSER="${PGUSER:-atlas}"
export PGPASSWORD="${PGPASSWORD:-atlas_dev_only}"
DB="${PGDATABASE:-atlasdb}"
OUT="${OUT:-$ROOT/docs/evidence/pulse-backup.tgz}"
TABLES="api_keys audit datasets market_events risk_policies sims sim_orders fills journal feed strategies models backtests checkpoints"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
echo "$TABLES" > "$TMP/TABLES.txt"
: > "$TMP/MANIFEST.txt"
for t in $TABLES; do
  CNT=$(psql -h "$PGHOST" -p "$PGPORT" -U "$PGUSER" -d "$DB" -tAc "SELECT count(*) FROM $t;")
  psql -h "$PGHOST" -p "$PGPORT" -U "$PGUSER" -d "$DB" -c "COPY $t TO STDOUT WITH CSV" -o "$TMP/$t.csv" -q
  SHA=$(sha256sum "$TMP/$t.csv" | cut -d' ' -f1)
  echo "$t rows=$CNT sha256=$SHA" | tee -a "$TMP/MANIFEST.txt"
done
tar -czf "$OUT" -C "$TMP" TABLES.txt MANIFEST.txt $(for t in $TABLES; do echo -n "$t.csv "; done)
echo "backup: $OUT ($(du -h "$OUT" | cut -f1))"
if [ "${RESTORE_TEST:-0}" = "1" ]; then
  echo "== restore test into scratch db =="
  SCRATCH="pulse_restore_$(date +%s)"
  psql -h "$PGHOST" -p "$PGPORT" -U "$PGUSER" -d "$DB" -c "CREATE DATABASE $SCRATCH;" >/dev/null
  trap 'psql -h "$PGHOST" -p "$PGPORT" -U "$PGUSER" -d "$DB" -c "DROP DATABASE IF EXISTS '"$SCRATCH"';" >/dev/null' EXIT
  psql -h "$PGHOST" -p "$PGPORT" -U "$PGUSER" -d "$SCRATCH" -q -f "$ROOT/migrations/001_init.sql" >/dev/null
  RDIR="$(mktemp -d)"; tar -xzf "$OUT" -C "$RDIR"
  while read -r line; do
    t=$(echo "$line" | cut -d' ' -f1)
    want=$(echo "$line" | sed 's/.*rows=\([0-9]*\).*/\1/')
    psql -h "$PGHOST" -p "$PGPORT" -U "$PGUSER" -d "$SCRATCH" -q -c "COPY $t FROM STDIN WITH CSV" < "$RDIR/$t.csv"
    got=$(psql -h "$PGHOST" -p "$PGPORT" -U "$PGUSER" -d "$SCRATCH" -tAc "SELECT count(*) FROM $t;")
    [ "$want" = "$got" ] || { echo "FAIL: $t manifest=$want restored=$got"; exit 1; }
  done < "$RDIR/MANIFEST.txt"
  rm -rf "$RDIR"
  echo "row counts match on ${TABLES}"
  echo BACKUP_OK
fi
