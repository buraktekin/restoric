#!/usr/bin/env bash
# End-to-end lab: real PostgreSQL + pgBackRest + pg_dump, with failure
# injection. For every scenario it asserts Restoric's exit code, assurance
# level and the specific rule results that must appear.
#
# Requirements: Linux, root, PostgreSQL server binaries, pgbackrest, gzip,
# zstd, and Go (unless RESTORIC_BIN points to a built restoric).
# Usage: sudo scripts/e2e-lab.sh     (E2E_LAB=/tmp/restoric-lab by default)
# In the lab image:  docker run --rm --user root -v "$PWD:/src" restoric-lab:18 \
#                      env RESTORIC_BIN=/usr/local/bin/restoric /src/scripts/e2e-lab.sh
set -euo pipefail
ROOT=$(cd "$(dirname "$0")/.." && pwd)
# Own variable name: the lab image sets LAB=/lab for the walkthrough, and this
# script deletes its directory on start.
LAB=${E2E_LAB:-/tmp/restoric-lab}
cd /
PG_BIN=${PG_BIN:-$(ls -d /usr/lib/postgresql/*/bin | sort -V | tail -1)}
PORT=${LAB_PORT:-5499}
R="$LAB/restoric"
PASS=0; FAILS=0

as_pg() { su postgres -s /bin/bash -c "$*"; }
stop_all() {
  for d in pgdata pgdata-tl pgdata64; do
    as_pg "$PG_BIN/pg_ctl -D $LAB/$d -m fast stop" >/dev/null 2>&1 || true
  done
}
on_exit() {
  local code=$?
  if [[ $code != 0 ]]; then
    echo "!! lab aborted (exit $code); last log lines:"
    for f in "$LAB"/*.log "$LAB"/log/*.log; do [[ -f $f ]] && { echo "---- $f"; tail -30 "$f"; }; done
  fi
  stop_all
}
trap on_exit EXIT

# expect NAME EXIT LEVEL [RULE=RESULT ...] -- restoric args...
#   LEVEL is 0-5, or "-" when no report is expected (exit 2).
#   RESULT is PASS, FAIL or UNKNOWN.
expect() {
  local name=$1 want=$2 level=$3; shift 3
  local rules=()
  while [[ $1 != -- ]]; do rules+=("$1"); shift; done; shift
  local out code=0 problems=()
  out=$("$R" "$@" 2>&1) || code=$?
  local got; got=$(echo "$out" | sed -nE 's/.*level ([0-9])\/5.*/\1/p' | head -1)
  [[ $code == "$want" ]] || problems+=("exit=$code want $want")
  [[ "${got:--}" == "$level" ]] || problems+=("level=${got:--} want $level")
  local r
  for r in "${rules[@]}"; do
    local id=${r%%=*} res=${r#*=} pat
    case $res in UNKNOWN) pat=' \?\? ' ;; *) pat=$res ;; esac
    echo "$out" | grep -qE "^ +${pat} +${id} " || problems+=("$id not $res")
  done
  if [[ ${#problems[@]} == 0 ]]; then
    PASS=$((PASS+1)); printf 'ok    %-46s exit=%s level=%s %s\n' "$name" "$code" "${got:--}" "${rules[*]:-}"
  else
    FAILS=$((FAILS+1)); printf 'FAIL  %-46s %s\n' "$name" "${problems[*]}"
    echo "$out" | sed 's/^/      /' | head -60
  fi
}

ok_if() { # name condition-command...
  local name=$1; shift
  if "$@"; then PASS=$((PASS+1)); printf 'ok    %s\n' "$name"
  else FAILS=$((FAILS+1)); printf 'FAIL  %s\n' "$name"; fi
}

seg_dir() { echo "$1"/archive/"$2"/*/0000000100000000; }
# second-newest WAL segment file in an archive directory
second_newest() { ls "$1" | grep -v backup | sort | tail -2 | head -1; }

echo "== build"
stop_all; rm -rf "$LAB"; mkdir -p "$LAB"; chmod 755 "$LAB"
if [[ -n ${RESTORIC_BIN:-} ]]; then cp "$RESTORIC_BIN" "$R"; else (cd "$ROOT" && go build -o "$R" ./cmd/restoric); fi
# The postgres user may not be able to enter the checkout (on GitHub runners
# /home/runner is 0750), so stage everything it runs inside the lab directory.
mkdir -p "$LAB/bin" && cp "$ROOT"/scripts/drill-*.sh "$LAB/bin/" && chmod 755 "$LAB/bin"/* "$R"
export RESTORIC="$R" RESTORIC_DRILL_KEY=${RESTORIC_DRILL_KEY:-$(head -c 32 /dev/urandom | base64)}
chown postgres "$LAB"
"$PG_BIN/postgres" --version; pgbackrest version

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

[seg64]
pg1-path=$LAB/pgdata64
pg1-port=$((PORT+3))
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
FULL=$(ls "$LAB/repo/backup/lab" | grep 'F$' | head -1)
for i in 1 2 3; do as_pg "$PSQL -c 'insert into orders(v) select 1 from generate_series(1,100)' -c 'select pg_switch_wal()' >/dev/null"; done
sleep 2
ROWS=$(as_pg "$PSQL -Atc 'select count(*) from orders'")
echo "select count(*) = $ROWS from orders" > "$LAB/checks.sql"; chmod 644 "$LAB/checks.sql"

echo "== drills"
as_pg "RESTORIC_DRILL_KEY='$RESTORIC_DRILL_KEY' RESTORIC=$R PGBACKREST_CONFIG=$LAB/pgbackrest.conf REPO_PATH=$LAB/repo PG_BIN=$PG_BIN CHECKS_SQL=$LAB/checks.sql $LAB/bin/drill-pgbackrest.sh lab > $LAB/drill.json 2>$LAB/drill.log"
as_pg "$PG_BIN/pg_dump -h $LAB -p $PORT -Fc -f $LAB/app.dump postgres && $PG_BIN/pg_dump -h $LAB -p $PORT -f $LAB/app.sql postgres && $PG_BIN/pg_dump -h $LAB -p $PORT -Ft -f $LAB/app.tar postgres && $PG_BIN/pg_dump -h $LAB -p $PORT -Fd -f $LAB/app.dir postgres && $PG_BIN/pg_dumpall -h $LAB -p $PORT --globals-only -f $LAB/globals.sql"
(cd "$LAB" && sha256sum app.dump > app.dump.sha256 && sha256sum app.sql > app.sql.sha256 && sha256sum app.tar > app.tar.sha256)
as_pg "RESTORIC_DRILL_KEY='$RESTORIC_DRILL_KEY' RESTORIC=$R PG_BIN=$PG_BIN CHECKS_SQL=$LAB/checks.sql $LAB/bin/drill-pgdump.sh $LAB/app.dump $LAB/globals.sql > $LAB/dump-drill.json 2>$LAB/dump-drill.log"
as_pg "RESTORIC_DRILL_KEY='$RESTORIC_DRILL_KEY' RESTORIC=$R PG_BIN=$PG_BIN $LAB/bin/drill-pgdump.sh $LAB/app.dump > $LAB/dump-drill-noglobals.json 2>$LAB/dump-drill-noglobals.log"

B=(--stanza lab --config "$LAB/pgbackrest.conf" --pg-bin "$PG_BIN")
D=(--drill "$LAB/drill.json")
ARCH=$(seg_dir "$LAB/repo" lab)

echo "== physical: healthy"
expect "no drill: integrity verified, not READY"   1 3 F05a=UNKNOWN F05b=UNKNOWN -- assess pgbackrest --repo "$LAB/repo" "${B[@]}"
expect "signed drill: READY"                       0 5 P04=PASS F05a=PASS F05b=PASS -- assess pgbackrest --repo "$LAB/repo" "${B[@]}" "${D[@]}" --save-evidence "$LAB/evidence.json"
expect "explicit --set of the full backup"         0 5 -- assess pgbackrest --repo "$LAB/repo" "${B[@]}" "${D[@]}" --set "$FULL"
expect "no --config: retention unknown"            1 1 F03=UNKNOWN -- assess pgbackrest --repo "$LAB/repo" --stanza lab --pg-bin "$PG_BIN" "${D[@]}"
expect "threshold 0.9 accepts metadata-only"       0 3 -- assess pgbackrest --repo "$LAB/repo" "${B[@]}" --threshold 0.9
expect "JSON output, READY exit code"              0 - -- assess pgbackrest --repo "$LAB/repo" "${B[@]}" "${D[@]}" --format json

echo "== physical: WAL failures"
cp -a "$LAB/repo" "$LAB/r-gap"; rm "$(seg_dir "$LAB/r-gap" lab)/$(second_newest "$ARCH")"
expect "WAL gap after backup"                      1 1 P04=FAIL -- assess pgbackrest --repo "$LAB/r-gap" "${B[@]}" "${D[@]}"
START=$(grep -m1 '^backup-archive-start=' "$LAB/repo/backup/lab/$FULL/backup.manifest" | cut -d'"' -f2)
cp -a "$LAB/repo" "$LAB/r-cons"; rm "$(seg_dir "$LAB/r-cons" lab)/$START"-*
expect "WAL needed for consistency missing"        1 1 P03=FAIL -- assess pgbackrest --repo "$LAB/r-cons" "${B[@]}" "${D[@]}"
cp -a "$LAB/repo" "$LAB/r-walbit"; W="$(seg_dir "$LAB/r-walbit" lab)/$(second_newest "$ARCH")"
gzip -dc "$W" > "$LAB/seg.raw"; printf X | dd of="$LAB/seg.raw" bs=1 seek=9000 conv=notrunc 2>/dev/null; gzip -c "$LAB/seg.raw" > "$W"
expect "WAL segment content altered"               1 2 P08=FAIL -- assess pgbackrest --repo "$LAB/r-walbit" "${B[@]}" "${D[@]}"
cp -a "$LAB/repo" "$LAB/r-waltrunc"; W="$(seg_dir "$LAB/r-waltrunc" lab)/$(second_newest "$ARCH")"
gzip -dc "$W" > "$LAB/seg.raw"; head -c 4096 "$LAB/seg.raw" | gzip -c > "$LAB/seg.gz"; mv "$LAB/seg.gz" "$W"
expect "WAL segment truncated"                     1 2 P08=FAIL -- assess pgbackrest --repo "$LAB/r-waltrunc" "${B[@]}" "${D[@]}"
cp -a "$LAB/repo" "$LAB/r-walgz"; W="$(seg_dir "$LAB/r-walgz" lab)/$(second_newest "$ARCH")"
head -c 100 "$W" > "$LAB/seg.gz"; mv "$LAB/seg.gz" "$W"
expect "WAL segment gzip stream broken"            1 1 P08=FAIL P07=UNKNOWN -- assess pgbackrest --repo "$LAB/r-walgz" "${B[@]}" "${D[@]}"
# A WAL segment from another cluster, named as the next segment.
as_pg "$PG_BIN/initdb -D $LAB/other -A trust >/dev/null"
cp -a "$LAB/repo" "$LAB/r-foreign"; FD=$(seg_dir "$LAB/r-foreign" lab)
LAST=$(ls "$FD" | grep -v backup | sort | tail -1 | cut -c1-24)
NEXT=$(printf '%s%08X' "${LAST:0:16}" $((16#${LAST:16:8} + 1)))
OTHER=$(ls "$LAB/other/pg_wal" | grep -E '^[0-9A-F]{24}$' | head -1)
SHA=$(sha1sum "$LAB/other/pg_wal/$OTHER" | cut -d' ' -f1); gzip -c "$LAB/other/pg_wal/$OTHER" > "$FD/$NEXT-$SHA.gz"
expect "WAL from a different cluster"              1 1 P07=FAIL -- assess pgbackrest --repo "$LAB/r-foreign" "${B[@]}" "${D[@]}"
cp -a "$LAB/repo" "$LAB/r-zstd"; ZD=$(seg_dir "$LAB/r-zstd" lab); W="$ZD/$(second_newest "$ARCH")"
gzip -dc "$W" | zstd -q -c > "${W%.gz}.zst"; rm "$W"
expect "zstd WAL is unverifiable, not corrupt"     1 1 P08=UNKNOWN P07=UNKNOWN P04=PASS -- assess pgbackrest --repo "$LAB/r-zstd" "${B[@]}" "${D[@]}"

echo "== physical: repository and environment failures"
cp -a "$LAB/repo" "$LAB/r-bit"; f=$(find "$LAB"/r-bit/backup/lab/*F/pg_data/base -name '*.gz' -size +1k -print -quit)
printf X | dd of="$f" bs=1 seek=30 conv=notrunc 2>/dev/null
expect "backup file bit flip"                      1 2 P02=FAIL -- assess pgbackrest --repo "$LAB/r-bit" "${B[@]}" "${D[@]}"
cp -a "$LAB/repo" "$LAB/r-missing"; rm "$(find "$LAB"/r-missing/backup/lab/*F/pg_data/base -name '*.gz' -print -quit)"
expect "backup file deleted"                       1 2 P02=FAIL -- assess pgbackrest --repo "$LAB/r-missing" "${B[@]}" "${D[@]}"
cp -a "$LAB/repo" "$LAB/r-noman"; rm "$LAB/r-noman/backup/lab/$FULL/backup.manifest"*
expect "backup.manifest deleted"                   1 0 P01=FAIL -- assess pgbackrest --repo "$LAB/r-noman" "${B[@]}"
expect "restore host lacks target major"           1 2 F04=FAIL -- assess pgbackrest --repo "$LAB/repo" "${B[@]}" "${D[@]}" --target-version 99
cp -a "$LAB/repo" "$LAB/r-garbage"; printf 'garbage' > "$LAB/r-garbage/backup/lab/backup.info"
expect "unreadable backup.info -> error"           2 - -- assess pgbackrest --repo "$LAB/r-garbage" "${B[@]}"
expect "unknown stanza -> error"                   2 - -- assess pgbackrest --repo "$LAB/repo" --stanza nope
expect "missing repository -> error"               2 - -- assess pgbackrest --repo "$LAB/does-not-exist" --stanza lab
expect "unknown --set -> error"                    2 - -- assess pgbackrest --repo "$LAB/repo" "${B[@]}" --set 20000101-000000F
expect "unknown flag -> error"                     2 - -- assess pgbackrest --repo "$LAB/repo" --stanza lab --bogus
expect "bad --color -> error"                      2 - -- assess pgbackrest --repo "$LAB/repo" "${B[@]}" --color rainbow

echo "== physical: drill evidence"
sed 's/heapallindexed/HEAPALLINDEXED/' "$LAB/drill.json" > "$LAB/drill-tampered.json"
expect "tampered drill record"                     1 3 F05a=UNKNOWN -- assess pgbackrest --repo "$LAB/repo" "${B[@]}" --drill "$LAB/drill-tampered.json"
expect "stale drill (+8 days)"                     1 3 F05a=UNKNOWN -- assess pgbackrest --repo "$LAB/repo" "${B[@]}" "${D[@]}" --as-of "$(date -u -d '+8 days' +%Y-%m-%dT%H:%M:%SZ)"
expect "drill from the future (-1 day)"            1 3 F05a=UNKNOWN -- assess pgbackrest --repo "$LAB/repo" "${B[@]}" "${D[@]}" --as-of "$(date -u -d '-1 day' +%Y-%m-%dT%H:%M:%SZ)"
RESTORIC_DRILL_KEY=wrong-key-wrong-key-wrong expect "wrong verification key" 1 3 F05a=UNKNOWN -- assess pgbackrest --repo "$LAB/repo" "${B[@]}" "${D[@]}"
expect "drill on the wrong record type"            2 - -- assess pgbackrest --repo "$LAB/repo" "${B[@]}" --drill "$LAB/evidence.json"
expect "drill sign/verify round trip"              0 - -- drill verify --in "$LAB/drill.json"

echo "== physical: incremental backups"
as_pg "$PSQL -c 'insert into orders(v) select 2 from generate_series(1,500)'"
as_pg "$PGB --type=diff backup"
expect "latest = diff backup, drill was for full"  1 3 P02=PASS F05a=UNKNOWN -- assess pgbackrest --repo "$LAB/repo" "${B[@]}" "${D[@]}"
expect "--set full still READY after diff"         0 5 -- assess pgbackrest --repo "$LAB/repo" "${B[@]}" "${D[@]}" --set "$FULL"
as_pg "$PGB --type=incr backup"
expect "latest = incr backup"                      1 3 P02=PASS P01=PASS -- assess pgbackrest --repo "$LAB/repo" "${B[@]}"

echo "== physical: timeline switch"
# Restore a copy of the repository, promote it, and let it archive timeline 2.
cp -a "$LAB/repo" "$LAB/r-tl"; chown -R postgres "$LAB/r-tl"
sed -e "s#repo1-path=$LAB/repo#repo1-path=$LAB/r-tl#" -e "s#pg1-path=$LAB/pgdata\$#pg1-path=$LAB/pgdata-tl#" \
    -e "s#lock-path=$LAB/lock#lock-path=$LAB/lock-tl#" -e "s#pg1-port=$PORT\$#pg1-port=$((PORT+2))#" "$LAB/pgbackrest.conf" > "$LAB/pgbackrest-tl.conf"
chmod 644 "$LAB/pgbackrest-tl.conf"
as_pg "mkdir -p $LAB/lock-tl $LAB/pgdata-tl && chmod 700 $LAB/pgdata-tl && PGBACKREST_CONFIG=$LAB/pgbackrest-tl.conf pgbackrest --stanza=lab --set=$FULL --type=immediate --target-action=promote restore"
cat >> "$LAB/pgdata-tl/postgresql.auto.conf" <<CONF
port = $((PORT+2))
archive_command = 'PGBACKREST_CONFIG=$LAB/pgbackrest-tl.conf pgbackrest --stanza=lab archive-push %p'
restore_command = 'PGBACKREST_CONFIG=$LAB/pgbackrest-tl.conf pgbackrest --stanza=lab archive-get %f "%p"'
CONF
as_pg "$PG_BIN/pg_ctl -D $LAB/pgdata-tl -l $LAB/pg-tl.log -w -t 120 start >/dev/null"
for _ in $(seq 1 60); do [[ $(as_pg "$PG_BIN/psql -h $LAB -p $((PORT+2)) -XAtc 'select pg_is_in_recovery()'" 2>/dev/null) == f ]] && break; sleep 1; done
as_pg "$PG_BIN/psql -h $LAB -p $((PORT+2)) -Xq -c 'insert into orders(v) values (1)' -c 'select pg_switch_wal()' >/dev/null"
sleep 3; as_pg "$PG_BIN/pg_ctl -D $LAB/pgdata-tl -m fast stop >/dev/null"
ok_if "timeline 2 history was archived"           test -n "$(ls "$LAB"/r-tl/archive/lab/*/00000002.history* 2>/dev/null)"
expect "later timeline exists -> unknown"          1 1 P05=UNKNOWN -- assess pgbackrest --repo "$LAB/r-tl" "${B[@]}" --set "$FULL"

echo "== physical: 64 MB WAL segments"
as_pg "$PG_BIN/initdb -D $LAB/pgdata64 -A trust --wal-segsize=64 >/dev/null"
cat >> "$LAB/pgdata64/postgresql.conf" <<CONF
port=$((PORT+3))
unix_socket_directories='$LAB'
listen_addresses=''
archive_mode=on
archive_command='PGBACKREST_CONFIG=$LAB/pgbackrest.conf pgbackrest --stanza=seg64 archive-push %p'
CONF
as_pg "$PG_BIN/pg_ctl -D $LAB/pgdata64 -l $LAB/pg64.log -w start >/dev/null"
P64="PGBACKREST_CONFIG=$LAB/pgbackrest.conf pgbackrest --stanza=seg64"
as_pg "$P64 stanza-create && $P64 check && $P64 --type=full backup"
for i in 1 2 3; do as_pg "$PG_BIN/psql -h $LAB -p $((PORT+3)) -Xq -c 'create table if not exists t(x int)' -c 'insert into t select generate_series(1,1000)' -c 'select pg_switch_wal()' >/dev/null"; done
sleep 2
B64=(--stanza seg64 --config "$LAB/pgbackrest.conf" --pg-bin "$PG_BIN")
expect "64 MB segments: healthy"                   1 3 P03=PASS P04=PASS P08=PASS -- assess pgbackrest --repo "$LAB/repo" "${B64[@]}"
cp -a "$LAB/repo" "$LAB/r-gap64"; A64=$(seg_dir "$LAB/r-gap64" seg64); rm "$A64/$(second_newest "$A64")"
expect "64 MB segments: WAL gap"                   1 1 P04=FAIL -- assess pgbackrest --repo "$LAB/r-gap64" "${B64[@]}"
as_pg "$PG_BIN/pg_ctl -D $LAB/pgdata64 -m fast stop >/dev/null"

echo "== physical: repository bundling (unsupported -> unknown)"
as_pg "$PGB --type=full --repo1-bundle backup"
expect "bundled backup: files unknown, not failed" 1 2 P02=UNKNOWN -- assess pgbackrest --repo "$LAB/repo" "${B[@]}"

echo "== logical"
expect "custom dump + globals"                     1 3 L05=PASS L06=PASS -- assess dump --file "$LAB/app.dump" --globals "$LAB/globals.sql"
expect "custom dump + signed drill: READY"         0 5 -- assess dump --file "$LAB/app.dump" --globals "$LAB/globals.sql" --drill "$LAB/dump-drill.json"
expect "plain dump + globals"                      1 3 L01=PASS -- assess dump --file "$LAB/app.sql" --globals "$LAB/globals.sql"
expect "tar dump + globals"                        1 3 L01=PASS L05=PASS -- assess dump --file "$LAB/app.tar" --globals "$LAB/globals.sql"
expect "directory dump: no checksum sidecar"       1 2 L05=PASS L06=UNKNOWN -- assess dump --file "$LAB/app.dir" --globals "$LAB/globals.sql"
expect "no globals file"                           1 1 L02=UNKNOWN -- assess dump --file "$LAB/app.dump"
expect "drill without roles fails the restore"     1 3 F05a=FAIL -- assess dump --file "$LAB/app.dump" --globals "$LAB/globals.sql" --drill "$LAB/dump-drill-noglobals.json"
head -c $(( $(stat -c%s "$LAB/app.sql") / 2 )) "$LAB/app.sql" > "$LAB/trunc.sql"
expect "truncated plain dump"                      1 1 L01=FAIL -- assess dump --file "$LAB/trunc.sql" --globals "$LAB/globals.sql"
head -c $(( $(stat -c%s "$LAB/app.dump") / 2 )) "$LAB/app.dump" > "$LAB/trunc.dump"
expect "truncated custom dump"                     1 2 L05=FAIL -- assess dump --file "$LAB/trunc.dump" --globals "$LAB/globals.sql"
cp "$LAB/app.dump" "$LAB/changed.dump"; sed 's/app.dump/changed.dump/' "$LAB/app.dump.sha256" > "$LAB/changed.dump.sha256"
printf Z | dd of="$LAB/changed.dump" bs=1 seek=4000 conv=notrunc 2>/dev/null
expect "dump changed after checksum"               1 2 L06=FAIL -- assess dump --file "$LAB/changed.dump" --globals "$LAB/globals.sql"
sed 's/^CREATE EXTENSION IF NOT EXISTS pgcrypto/CREATE EXTENSION IF NOT EXISTS restoric_missing_ext/' "$LAB/app.sql" > "$LAB/needs-ext.sql"
expect "extension missing on restore host"         1 2 L04=FAIL -- assess dump --file "$LAB/needs-ext.sql" --globals "$LAB/globals.sql"
: > "$LAB/empty.dump"
expect "empty dump file"                           1 0 F01=FAIL -- assess dump --file "$LAB/empty.dump"
echo "just some text" > "$LAB/not-a-dump.txt"
expect "not a dump at all"                         1 0 F01=FAIL -- assess dump --file "$LAB/not-a-dump.txt"
expect "missing dump file -> error"                2 - -- assess dump --file "$LAB/nope.dump"

echo "== snapshots (fixtures)"
T="$ROOT/internal/collectors/snapshot/testdata"
expect "consistency-group snapshot"                1 3 S02=PASS -- assess snapshot --manifest "$T/crash-cg.json" --pg-bin "$PG_BIN" --target-version "$("$PG_BIN/postgres" --version | sed -E 's/^[^0-9]*([0-9]+).*/\1/')"
expect "volumes snapshotted apart"                 1 1 S02=FAIL -- assess snapshot --manifest "$T/crash-no-cg.json" --pg-bin "$PG_BIN"
expect "WAL volume missing"                        1 1 S01=FAIL -- assess snapshot --manifest "$T/missing-wal.json" --pg-bin "$PG_BIN"
expect "CNPG snapshot not ready"                   1 1 S03=FAIL S05=UNKNOWN -- assess snapshot --k8s "$T/k8s-cnpg.json" --backup pg-main-20261107 --method backup_api --pg-version 16 --expect-roles data,wal --pg-bin "$PG_BIN"
expect "CNPG backup name not found -> error"       2 - -- assess snapshot --k8s "$T/k8s-cnpg.json" --backup nope --method cold --pg-version 16

echo "== determinism"
"$R" replay --evidence "$LAB/evidence.json" --format json > "$LAB/r1.json" || true
"$R" replay --evidence "$LAB/evidence.json" --format json > "$LAB/r2.json" || true
ok_if "replay is byte-identical"                  cmp -s "$LAB/r1.json" "$LAB/r2.json"
ok_if "replay keeps the READY verdict"            grep -q '"verdict": "READY"' "$LAB/r1.json"

echo; echo "== $PASS passed, $FAILS failed"
[[ $FAILS == 0 ]]
