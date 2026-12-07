#!/usr/bin/env bash
# End-to-end lab: real PostgreSQL + pgBackRest + pg_dump, with failure
# injection. Asserts Restoric's verdict and exit code for every scenario.
#
# Requirements: Linux, root, PostgreSQL (PG_BIN), pgbackrest, Go.
# Usage: sudo scripts/e2e-lab.sh            (LAB=/tmp/restoric-lab by default)
set -euo pipefail
ROOT=$(cd "$(dirname "$0")/.." && pwd)
LAB=${LAB:-/tmp/restoric-lab}
PG_BIN=${PG_BIN:-$(ls -d /usr/lib/postgresql/*/bin | sort -V | tail -1)}
PORT=${LAB_PORT:-5499}
R="$LAB/restoric"
PASS=0; FAILS=0

as_pg() { su postgres -s /bin/bash -c "$*"; }
cleanup() { as_pg "$PG_BIN/pg_ctl -D $LAB/pgdata -m fast stop" >/dev/null 2>&1 || true; }
on_exit() {
  local code=$?
  if [[ $code != 0 ]]; then
    for f in "$LAB"/*.log; do [[ -f $f ]] && { echo "---- $f"; tail -40 "$f"; }; done
  fi
  cleanup
}
trap on_exit EXIT

expect() { # name expected-exit expected-level -- restoric args...
  local name=$1 want=$2 level=$3; shift 4
  local out code=0
  out=$("$R" "$@" 2>&1) || code=$?
  local got; got=$(echo "$out" | sed -nE 's/.*level ([0-9])\/5.*/\1/p' | head -1)
  if [[ $code == "$want" && "${got:-x}" == "$level" ]]; then
    PASS=$((PASS+1)); printf 'ok    %-40s exit=%s level=%s\n' "$name" "$code" "$got"
  else
    FAILS=$((FAILS+1)); printf 'FAIL  %-40s exit=%s level=%s (want exit=%s level=%s)\n' "$name" "$code" "${got:-?}" "$want" "$level"
    echo "$out" | sed 's/^/      /' | head -40
  fi
}

echo "== build"
cleanup; rm -rf "$LAB"; mkdir -p "$LAB"; chmod 755 "$LAB"
(cd "$ROOT" && go build -o "$R" ./cmd/restoric)
# The postgres user may not be able to enter the checkout (on GitHub runners
# /home/runner is 0750), so stage everything it runs inside the lab directory.
mkdir -p "$LAB/bin" && cp "$ROOT"/scripts/drill-*.sh "$LAB/bin/" && chmod 755 "$LAB/bin"/* "$R"
export RESTORIC="$R" RESTORIC_DRILL_KEY=${RESTORIC_DRILL_KEY:-$(head -c 32 /dev/urandom | base64)}
chown postgres "$LAB"

echo "== cluster + pgBackRest"
cat > "$LAB/pgbackrest.conf" <<CONF
[global]
repo1-path=$LAB/repo
repo1-retention-full=2
start-fast=y
log-level-console=warn
log-path=$LAB/log
lock-path=$LAB/lock

[lab]
pg1-path=$LAB/pgdata
pg1-port=$PORT
pg1-socket-path=$LAB
CONF
chmod 644 "$LAB/pgbackrest.conf"
export PGBACKREST_CONFIG="$LAB/pgbackrest.conf"
PGB="PGBACKREST_CONFIG=$LAB/pgbackrest.conf pgbackrest --stanza=lab"
as_pg "mkdir -p $LAB/repo $LAB/log $LAB/lock && $PG_BIN/initdb -D $LAB/pgdata -k -A trust >/dev/null"
cat >> "$LAB/pgdata/postgresql.conf" <<CONF
port=$PORT
unix_socket_directories='$LAB'
listen_addresses=''
archive_mode=on
archive_command='PGBACKREST_CONFIG=$LAB/pgbackrest.conf pgbackrest --stanza=lab archive-push %p'
CONF
as_pg "$PG_BIN/pg_ctl -D $LAB/pgdata -l $LAB/pg.log -w start >/dev/null"
PSQL="$PG_BIN/psql -h $LAB -p $PORT -Xq"
as_pg "$PGB stanza-create && $PGB check"
as_pg "$PSQL -c 'create extension pgcrypto' -c 'create role app_owner' -c 'create table orders(id serial primary key, v text)' -c 'alter table orders owner to app_owner' -c \"insert into orders(v) select md5(i::text) from generate_series(1,50000) i\""
as_pg "$PGB --type=full backup"
for i in 1 2 3; do as_pg "$PSQL -c 'insert into orders(v) select 1 from generate_series(1,100)' -c 'select pg_switch_wal()' >/dev/null"; done
sleep 2
ROWS=$(as_pg "$PSQL -Atc 'select count(*) from orders'")
echo "select count(*) = $ROWS from orders" > "$LAB/checks.sql"; chmod 644 "$LAB/checks.sql"

echo "== drills"
as_pg "RESTORIC_DRILL_KEY='$RESTORIC_DRILL_KEY' RESTORIC=$R PGBACKREST_CONFIG=$LAB/pgbackrest.conf REPO_PATH=$LAB/repo PG_BIN=$PG_BIN CHECKS_SQL=$LAB/checks.sql $LAB/bin/drill-pgbackrest.sh lab > $LAB/drill.json 2>$LAB/drill.log"
as_pg "$PG_BIN/pg_dump -h $LAB -p $PORT -Fc -f $LAB/app.dump postgres && $PG_BIN/pg_dump -h $LAB -p $PORT -f $LAB/app.sql postgres && $PG_BIN/pg_dumpall -h $LAB -p $PORT --globals-only -f $LAB/globals.sql"
(cd "$LAB" && sha256sum app.dump > app.dump.sha256 && sha256sum app.sql > app.sql.sha256)
as_pg "RESTORIC_DRILL_KEY='$RESTORIC_DRILL_KEY' RESTORIC=$R PG_BIN=$PG_BIN CHECKS_SQL=$LAB/checks.sql $LAB/bin/drill-pgdump.sh $LAB/app.dump $LAB/globals.sql > $LAB/dump-drill.json 2>$LAB/dump-drill.log"

echo "== physical scenarios"
B=(--stanza lab --config "$LAB/pgbackrest.conf" --pg-bin "$PG_BIN")
expect "healthy, no drill"            1 3 -- assess pgbackrest --repo "$LAB/repo" "${B[@]}"
expect "healthy + signed drill"       0 5 -- assess pgbackrest --repo "$LAB/repo" "${B[@]}" --drill "$LAB/drill.json" --save-evidence "$LAB/evidence.json"
cp -a "$LAB/repo" "$LAB/r-gap"; rm "$LAB"/r-gap/archive/lab/*/0000000100000000/000000010000000000000004-*
expect "WAL gap after backup"         1 1 -- assess pgbackrest --repo "$LAB/r-gap" "${B[@]}" --drill "$LAB/drill.json"
cp -a "$LAB/repo" "$LAB/r-cons"; rm "$LAB"/r-cons/archive/lab/*/0000000100000000/000000010000000000000003-*
expect "consistency WAL missing"      1 1 -- assess pgbackrest --repo "$LAB/r-cons" "${B[@]}"
cp -a "$LAB/repo" "$LAB/r-bit"; f=$(find "$LAB"/r-bit/backup/lab/*F/pg_data/base/5 -name '*.gz' -size +1k -print -quit); printf X | dd of="$f" bs=1 seek=30 conv=notrunc 2>/dev/null
expect "backup file bit flip"         1 2 -- assess pgbackrest --repo "$LAB/r-bit" "${B[@]}"
sed 's/heapallindexed/HEAPALLINDEXED/' "$LAB/drill.json" > "$LAB/drill-tampered.json"
expect "tampered drill record"        1 3 -- assess pgbackrest --repo "$LAB/repo" "${B[@]}" --drill "$LAB/drill-tampered.json"
expect "stale drill (+8 days)"        1 3 -- assess pgbackrest --repo "$LAB/repo" "${B[@]}" --drill "$LAB/drill.json" --as-of "$(date -u -d '+8 days' +%Y-%m-%dT%H:%M:%SZ)"
expect "restore host lacks PG 99"     1 2 -- assess pgbackrest --repo "$LAB/repo" "${B[@]}" --target-version 99

echo "== logical scenarios"
expect "custom dump, no drill"        1 3 -- assess dump --file "$LAB/app.dump" --globals "$LAB/globals.sql"
expect "custom dump + signed drill"   0 5 -- assess dump --file "$LAB/app.dump" --globals "$LAB/globals.sql" --drill "$LAB/dump-drill.json"
expect "plain dump"                   1 3 -- assess dump --file "$LAB/app.sql" --globals "$LAB/globals.sql"
expect "dump without globals"         1 1 -- assess dump --file "$LAB/app.dump"
head -c $(( $(stat -c%s "$LAB/app.sql") / 2 )) "$LAB/app.sql" > "$LAB/trunc.sql"
expect "truncated plain dump"         1 1 -- assess dump --file "$LAB/trunc.sql" --globals "$LAB/globals.sql"
head -c $(( $(stat -c%s "$LAB/app.dump") / 2 )) "$LAB/app.dump" > "$LAB/trunc.dump"
expect "truncated custom dump"        1 2 -- assess dump --file "$LAB/trunc.dump" --globals "$LAB/globals.sql"

echo "== snapshot scenarios (fixtures)"
T="$ROOT/internal/collectors/snapshot/testdata"
expect "consistency-group snapshot"   1 3 -- assess snapshot --manifest "$T/crash-cg.json" --pg-bin "$PG_BIN"
expect "volumes snapshotted apart"    1 1 -- assess snapshot --manifest "$T/crash-no-cg.json" --pg-bin "$PG_BIN"
expect "WAL volume missing"           1 1 -- assess snapshot --manifest "$T/missing-wal.json" --pg-bin "$PG_BIN"

echo "== determinism"
"$R" replay --evidence "$LAB/evidence.json" --format json > "$LAB/r1.json" || true
"$R" replay --evidence "$LAB/evidence.json" --format json > "$LAB/r2.json" || true
if cmp -s "$LAB/r1.json" "$LAB/r2.json" && grep -q '"verdict": "READY"' "$LAB/r1.json"; then
  PASS=$((PASS+1)); echo "ok    replay is byte-identical and READY"
else FAILS=$((FAILS+1)); echo "FAIL  replay differs"; fi

echo; echo "== $PASS passed, $FAILS failed"
[[ $FAILS == 0 ]]
