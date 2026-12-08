#!/usr/bin/env bash
# Runs the steps of docs/walkthrough.md in order, printing every command
# before running it. Use it to replay the guide, or in CI to prove it works.
#
# Usage (inside the restoric-lab container, as the postgres user):
#   lab.sh all            run every step
#   lab.sh 1 6 8          run selected steps
#
# Steps:
#   1 start PostgreSQL with WAL archiving   7  run a restore drill
#   2 create the pgBackRest stanza          8  assess with the drill -> READY
#   3 load the sample shop database         9  break the backups on purpose
#   4 take a full backup                    10 logical dumps (pg_dump)
#   5 keep writing, archive more WAL        11 storage snapshots
#   6 first assessment                      12 JSON and exit codes for CI
set -euo pipefail

LAB=${LAB:-/lab}
QS=${QS:-$LAB/quickstart}
ARCHIVE=$LAB/repo/archive/shop/16-1/0000000100000000

say()  { printf '\n\033[1;35m## %s\033[0m\n' "$*"; }
run()  { printf '\033[1;32m$\033[0m %s\n' "$*"; bash -o pipefail -c "$*"; }
# assess commands exit 1 when NOT_READY; that is an expected outcome here.
show() { printf '\033[1;32m$\033[0m %s\n' "$*"; bash -o pipefail -c "$*" || echo "(exit code $?)"; }
key()  { RESTORIC_DRILL_KEY=$(cat "$LAB/drill.key"); export RESTORIC_DRILL_KEY; }

step1() {
  say "1. Start PostgreSQL 16 with WAL archiving"
  run "initdb -D $LAB/pgdata --data-checksums >/dev/null"
  run "cat >> $LAB/pgdata/postgresql.conf <<'CONF'
listen_addresses = ''
unix_socket_directories = '/tmp'
wal_level = replica
archive_mode = on
archive_command = 'pgbackrest --stanza=shop archive-push %p'
CONF"
  run "pg_ctl -D $LAB/pgdata -l $LAB/postgres.log -w start"
}

step2() {
  say "2. Create the pgBackRest stanza and check archiving"
  run "pgbackrest --stanza=shop stanza-create"
  run "pgbackrest --stanza=shop check"
}

step3() {
  say "3. Load the sample shop database"
  run "createdb shop"
  run "psql -q -d shop -f $QS/seed.sql"
  run "psql -d shop -c 'select (select count(*) from customers) customers, (select count(*) from orders) orders, (select count(*) from order_items) items'"
}

step4() {
  say "4. Take a full backup"
  run "pgbackrest --stanza=shop --type=full backup"
  run "pgbackrest --stanza=shop info"
}

step5() {
  say "5. Keep writing after the backup, and push the WAL to the archive"
  run "psql -q -d shop -f $QS/new-orders.sql"
  # Each round writes some WAL, then closes the segment so it gets archived.
  run "for i in 1 2 3; do psql -q -d shop -c \"update products set price_cents = price_cents + 1 where id <= 50\"; psql -qAt -c 'select pg_switch_wal()' >/dev/null; done"
  run "sleep 2; ls $ARCHIVE | cut -c1-24 | uniq"
}

step6() {
  say "6. First assessment: no restore has been proven yet"
  show "restoric assess pgbackrest --repo $LAB/repo --stanza shop --config /etc/pgbackrest/pgbackrest.conf"
}

step7() {
  say "7. Run a restore drill (restore into a sandbox, verify, sign)"
  run "head -c 32 /dev/urandom | base64 > $LAB/drill.key && chmod 600 $LAB/drill.key"
  key
  run "CHECKS_SQL=$QS/checks.sql CHECKS_DB=shop drill-pgbackrest.sh shop > $LAB/drill.json"
  run "restoric drill verify --in $LAB/drill.json"
  run "grep -E '\"(reached_consistency|check|result)\"' $LAB/drill.json"
}

step8() {
  say "8. Assess again with the signed drill record"
  key
  show "restoric assess pgbackrest --repo $LAB/repo --stanza shop --config /etc/pgbackrest/pgbackrest.conf --drill $LAB/drill.json"
}

step9() {
  say "9a. Break it: lose one archived WAL segment"
  key
  run "rm -rf $LAB/repo-gap && cp -a $LAB/repo $LAB/repo-gap"
  run "SEG=\$(ls $LAB/repo-gap/archive/shop/16-1/0000000100000000 | grep -v backup | sort | tail -2 | head -1); echo \"deleting \$SEG\"; rm $LAB/repo-gap/archive/shop/16-1/0000000100000000/\$SEG"
  show "restoric assess pgbackrest --repo $LAB/repo-gap --stanza shop --config /etc/pgbackrest/pgbackrest.conf --drill $LAB/drill.json"
  say "9b. Break it: flip one byte inside a backed-up table file"
  run "rm -rf $LAB/repo-rot && cp -a $LAB/repo $LAB/repo-rot"
  run "F=\$(find $LAB/repo-rot/backup/shop -path '*F/pg_data/base/*' -name '*.gz' -size +8k | sort | head -1); printf X | dd of=\"\$F\" bs=1 seek=100 conv=notrunc 2>/dev/null; echo \"corrupted \${F#$LAB/}\""
  show "restoric assess pgbackrest --repo $LAB/repo-rot --stanza shop --config /etc/pgbackrest/pgbackrest.conf --drill $LAB/drill.json"
}

step10() {
  say "10. Logical backups with pg_dump"
  key
  run "pg_dump -Fc -d shop -f $LAB/shop.dump"
  run "pg_dumpall --globals-only -f $LAB/globals.sql"
  run "cd $LAB && sha256sum shop.dump > shop.dump.sha256"
  show "restoric assess dump --file $LAB/shop.dump"
  run "CHECKS_SQL=$QS/checks.sql drill-pgdump.sh $LAB/shop.dump $LAB/globals.sql > $LAB/dump-drill.json"
  show "restoric assess dump --file $LAB/shop.dump --globals $LAB/globals.sql --drill $LAB/dump-drill.json"
  run "head -c 300000 $LAB/shop.dump > $LAB/truncated.dump"
  show "restoric assess dump --file $LAB/truncated.dump --globals $LAB/globals.sql"
}

step11() {
  say "11. Storage snapshots"
  show "restoric assess snapshot --manifest $QS/snapshots/good.json"
  show "restoric assess snapshot --manifest $QS/snapshots/split.json"
  show "restoric assess snapshot --manifest $QS/snapshots/missing-wal.json"
}

step12() {
  say "12. JSON report and exit codes for scripts and CI"
  key
  show "restoric assess pgbackrest --repo $LAB/repo --stanza shop --config /etc/pgbackrest/pgbackrest.conf --drill $LAB/drill.json --format json > $LAB/report.json; echo \"exit code: \$?\""
  run "grep -E '\"(verdict|confidence|assurance_level)\"' $LAB/report.json"
}

if [[ $# -eq 0 ]]; then
  sed -n '2,20p' "$0"
  exit 2
fi
[[ $1 == all ]] && set -- 1 2 3 4 5 6 7 8 9 10 11 12
for s in "$@"; do "step$s"; done
