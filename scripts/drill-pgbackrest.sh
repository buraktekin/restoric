#!/usr/bin/env bash
# Reference restore-drill runner for pgBackRest (ADR-0003).
#
# Restores one backup into a throwaway sandbox, proves the server reaches
# consistency, validates data, and emits a signed restoric.drill/v1 record.
# Restoric itself never restores; this script is the external runner.
#
# Usage: drill-pgbackrest.sh STANZA [SET] > drill.json
# Env:   RESTORIC_DRILL_KEY (required)  PG_BIN  REPO_PATH  SANDBOX  DRILL_PORT
#        RESTORIC (path to restoric)    CHECKS_SQL (file: one query per line, each must return t)
#        CHECKS_DB (database CHECKS_SQL runs in, default postgres)
set -euo pipefail

STANZA=${1:?stanza required}
SET=${2:-}
PG_BIN=${PG_BIN:-$(dirname "$(command -v postgres || echo /usr/lib/postgresql/16/bin/postgres)")}
REPO_PATH=${REPO_PATH:?REPO_PATH (pgBackRest repo1-path) required}
SANDBOX=${SANDBOX:-$(mktemp -d /tmp/restoric-drill.XXXXXX)}
PORT=${DRILL_PORT:-55432}
RESTORIC=${RESTORIC:-restoric}
: "${RESTORIC_DRILL_KEY:?set RESTORIC_DRILL_KEY}"

log() { echo "drill: $*" >&2; }
now() { date -u +%Y-%m-%dT%H:%M:%SZ; }
cleanup() { "$PG_BIN/pg_ctl" -D "$SANDBOX/data" -m immediate stop >/dev/null 2>&1 || true; rm -rf "$SANDBOX"; }
trap cleanup EXIT

if [[ -z "$SET" ]]; then
  SET=$(basename "$(readlink -f "$REPO_PATH/backup/$STANZA/latest")")
fi
MANIFEST="$REPO_PATH/backup/$STANZA/$SET/backup.manifest"
BASE_HASH="sha256:$(sha256sum "$MANIFEST" | cut -d' ' -f1)"
STARTED=$(now)
PGVER=$("$PG_BIN/postgres" --version | sed -E 's/.*\) ([0-9.]+).*/\1/')
log "restoring $STANZA/$SET into $SANDBOX"

mkdir -p "$SANDBOX/data" && chmod 700 "$SANDBOX/data"
pgbackrest --stanza="$STANZA" --set="$SET" --pg1-path="$SANDBOX/data" --type=default restore >&2

# Isolate the sandbox: never archive into the production repository.
cat >> "$SANDBOX/data/postgresql.auto.conf" <<CONF
port = $PORT
unix_socket_directories = '$SANDBOX'
listen_addresses = ''
archive_mode = off
archive_command = '/bin/true'
CONF

REACHED=false; CONNECTED=false; VALIDATIONS=()
add_check() { VALIDATIONS+=("{\"check\":\"$1\",\"result\":\"$2\",\"detail\":\"$3\"}"); }
PSQL=("$PG_BIN/psql" -h "$SANDBOX" -p "$PORT" -X -qAt -v ON_ERROR_STOP=1)

if "$PG_BIN/pg_ctl" -D "$SANDBOX/data" -l "$SANDBOX/server.log" -w -t 600 start >&2; then
  for _ in $(seq 1 600); do
    if [[ "$("${PSQL[@]}" -d postgres -c 'select pg_is_in_recovery()' 2>/dev/null)" == "f" ]]; then
      REACHED=true; CONNECTED=true; break
    fi
    sleep 1
  done
fi
TARGET="end of archive"
if $REACHED; then
  TARGET="end of archive, promoted at $("${PSQL[@]}" -d postgres -c 'select pg_current_wal_lsn()')"
  # amcheck: verify every btree index, including heap cross-checks.
  failed=0; checked=0
  for db in $("${PSQL[@]}" -d postgres -c "select datname from pg_database where datallowconn"); do
    "${PSQL[@]}" -d "$db" -c 'create extension if not exists amcheck' >/dev/null
    n=$("${PSQL[@]}" -d "$db" -c "select count(*) from (select bt_index_check(c.oid, true) from pg_index i join pg_class c on c.oid=i.indexrelid join pg_am a on a.oid=c.relam where a.amname='btree' and c.relpersistence <> 't' and i.indisvalid) s" 2>"$SANDBOX/amcheck.err") || failed=1
    checked=$((checked + ${n:-0}))
  done
  if [[ $failed == 0 ]]; then add_check amcheck pass "$checked btree indexes verified with heapallindexed"
  else add_check amcheck fail "$(head -c 200 "$SANDBOX/amcheck.err" | tr '"\n' "' ")"; fi
  # Full read: every row of every table must be readable.
  # Write to stdout, not -f /dev/null: pg_dumpall would try to fsync /dev/null.
  if "$PG_BIN/pg_dumpall" -h "$SANDBOX" -p "$PORT" >/dev/null 2>"$SANDBOX/dump.err"; then
    add_check full_read pass "pg_dumpall read all databases"
  else add_check full_read fail "$(head -c 200 "$SANDBOX/dump.err" | tr '"\n' "' ")"; fi
  # Custom checks: each query must return t.
  if [[ -n "${CHECKS_SQL:-}" ]]; then
    i=0
    while IFS= read -r q; do
      [[ -z "$q" ]] && continue; i=$((i+1))
      got=$("${PSQL[@]}" -d "${CHECKS_DB:-postgres}" -c "$q" </dev/null 2>&1 | head -c 120 | tr -d '\n' | tr '"' "'") || true
      if [[ "$got" == "t" ]]; then add_check "custom_$i" pass "${q:0:120}"
      else add_check "custom_$i" fail "${q:0:80} returned: $got"; fi
    done < "$CHECKS_SQL"
  fi
fi

FINISHED=$(now)
VJSON=$(IFS=,; echo "${VALIDATIONS[*]:-}")
cat > "$SANDBOX/drill.json" <<JSON
{"schema":"restoric.drill/v1","base_hash":"$BASE_HASH","family":"physical","target":"$TARGET",
 "started_at":"$STARTED","finished_at":"$FINISHED","pg_version":"$PGVER",
 "reached_consistency":$REACHED,"accepted_connections":$CONNECTED,
 "validations":[${VJSON}],"runner":{"name":"drill-pgbackrest.sh","version":"0.0.1"},"signature":""}
JSON
"$RESTORIC" drill sign --in "$SANDBOX/drill.json"
log "done: consistency=$REACHED"
