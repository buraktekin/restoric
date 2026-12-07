#!/usr/bin/env bash
# Reference restore-drill runner for pg_dump archives (ADR-0003).
#
# Creates a throwaway cluster, restores globals and the dump with
# stop-on-error, validates data, and emits a signed restoric.drill/v1 record.
#
# Usage: drill-pgdump.sh DUMP [GLOBALS] > drill.json
# Env:   RESTORIC_DRILL_KEY (required)  PG_BIN  DRILL_PORT  RESTORIC  CHECKS_SQL
set -euo pipefail

DUMP=${1:?dump path required}
GLOBALS=${2:-}
PG_BIN=${PG_BIN:-$(dirname "$(command -v postgres || echo /usr/lib/postgresql/16/bin/postgres)")}
PORT=${DRILL_PORT:-55433}
RESTORIC=${RESTORIC:-restoric}
: "${RESTORIC_DRILL_KEY:?set RESTORIC_DRILL_KEY}"
SANDBOX=$(mktemp -d /tmp/restoric-dumpdrill.XXXXXX)
log() { echo "drill: $*" >&2; }
now() { date -u +%Y-%m-%dT%H:%M:%SZ; }
cleanup() { "$PG_BIN/pg_ctl" -D "$SANDBOX/data" -m immediate stop >/dev/null 2>&1 || true; rm -rf "$SANDBOX"; }
trap cleanup EXIT

BASE_HASH="sha256:$(sha256sum "$DUMP" | cut -d' ' -f1)"
STARTED=$(now)
PGVER=$("$PG_BIN/postgres" --version | sed -E 's/.*\) ([0-9.]+).*/\1/')
"$PG_BIN/initdb" -D "$SANDBOX/data" -A trust -U postgres >/dev/null
"$PG_BIN/pg_ctl" -D "$SANDBOX/data" -l "$SANDBOX/server.log" -w \
  -o "-p $PORT -k $SANDBOX -c listen_addresses=''" start >&2
PSQL=("$PG_BIN/psql" -h "$SANDBOX" -p "$PORT" -U postgres -X -qAt)
REACHED=false; CONNECTED=false; VALIDATIONS=()
add_check() { VALIDATIONS+=("{\"check\":\"$1\",\"result\":\"$2\",\"detail\":\"$3\"}"); }
clean() { head -c 200 "$1" | tr -d '\n' | tr '"' "'"; }

[[ -n "$GLOBALS" ]] && "${PSQL[@]}" -d postgres -f "$GLOBALS" >/dev/null 2>"$SANDBOX/globals.err" || true
"${PSQL[@]}" -d postgres -c 'create database restored' >/dev/null
log "restoring $DUMP"
if head -c 5 "$DUMP" | grep -q PGDMP || [[ -d "$DUMP" ]]; then
  RESTORE=("$PG_BIN/pg_restore" -h "$SANDBOX" -p "$PORT" -U postgres -d restored --exit-on-error "$DUMP")
else
  RESTORE=("${PSQL[@]}" -d restored -v ON_ERROR_STOP=1 -f "$DUMP")
fi
if "${RESTORE[@]}" >/dev/null 2>"$SANDBOX/restore.err"; then
  REACHED=true; CONNECTED=true
  add_check restore pass "dump restored with stop-on-error"
  if "${PSQL[@]}" -d restored -c 'create extension if not exists amcheck' >/dev/null 2>&1 &&
     n=$("${PSQL[@]}" -d restored -v ON_ERROR_STOP=1 -c "select count(*) from (select bt_index_check(c.oid, true) from pg_index i join pg_class c on c.oid=i.indexrelid join pg_am a on a.oid=c.relam where a.amname='btree' and c.relpersistence <> 't' and i.indisvalid) s" 2>"$SANDBOX/amcheck.err"); then
    add_check amcheck pass "$n btree indexes verified with heapallindexed"
  else add_check amcheck fail "$(clean "$SANDBOX/amcheck.err")"; fi
  if "$PG_BIN/pg_dumpall" -h "$SANDBOX" -p "$PORT" -U postgres >/dev/null 2>"$SANDBOX/dump.err"; then
    add_check full_read pass "pg_dumpall read all databases"
  else add_check full_read fail "$(clean "$SANDBOX/dump.err")"; fi
  if [[ -n "${CHECKS_SQL:-}" ]]; then
    i=0
    while IFS= read -r q; do
      [[ -z "$q" ]] && continue; i=$((i+1))
      got=$("${PSQL[@]}" -d restored -c "$q" </dev/null 2>&1 | head -c 120 | tr -d '\n' | tr '"' "'") || true
      if [[ "$got" == "t" ]]; then add_check "custom_$i" pass "${q:0:120}"
      else add_check "custom_$i" fail "${q:0:80} returned: $got"; fi
    done < "$CHECKS_SQL"
  fi
else
  add_check restore fail "$(clean "$SANDBOX/restore.err")"
fi
FINISHED=$(now)
VJSON=$(IFS=,; echo "${VALIDATIONS[*]:-}")
cat > "$SANDBOX/drill.json" <<JSON
{"schema":"restoric.drill/v1","base_hash":"$BASE_HASH","family":"logical","target":"dump snapshot time",
 "started_at":"$STARTED","finished_at":"$FINISHED","pg_version":"$PGVER",
 "reached_consistency":$REACHED,"accepted_connections":$CONNECTED,
 "validations":[${VJSON}],"runner":{"name":"drill-pgdump.sh","version":"0.0.1"},"signature":""}
JSON
"$RESTORIC" drill sign --in "$SANDBOX/drill.json"
log "done: restored=$REACHED"
