#!/usr/bin/env bash
# Captures real, coloured restoric output for the README screenshots.
# Run inside the restoric-lab container after `lab.sh all`:
#   capture.sh OUTDIR
# Then render on any machine with Python 3:
#   python3 scripts/screenshots/ansi2svg.py OUTDIR docs/assets
# Each OUTDIR/<name>.ansi holds "$ command" lines followed by their output.
set -uo pipefail
OUT=${1:?output dir}; mkdir -p "$OUT"
LAB=${LAB:-/lab}
CONF=/etc/pgbackrest/pgbackrest.conf
RESTORIC_DRILL_KEY=$(cat "$LAB/drill.key"); export RESTORIC_DRILL_KEY
ARCH=$(cd "$LAB/repo" && echo archive/shop/*/0000000100000000)

shot() { # name, then commands (each run in a pseudo-terminal so colours are on)
  local name=$1; shift
  : > "$OUT/$name.ansi"
  for c in "$@"; do
    printf '$ %s\n' "$c" >> "$OUT/$name.ansi"
    script -qec "$c" /dev/null | tr -d '\r' >> "$OUT/$name.ansi"
  done
}

shot assess-first \
  "restoric assess pgbackrest --repo $LAB/repo --stanza shop --config $CONF"

shot drill \
  "CHECKS_SQL=$LAB/quickstart/checks.sql CHECKS_DB=shop drill-pgbackrest.sh shop > $LAB/drill.json" \
  "restoric drill verify --in $LAB/drill.json" \
  "grep -E '\"(reached_consistency|check|detail)\"' $LAB/drill.json"
RESTORIC_DRILL_KEY=$(cat "$LAB/drill.key"); export RESTORIC_DRILL_KEY

shot assess-ready \
  "restoric assess pgbackrest --repo $LAB/repo --stanza shop --config $CONF --drill $LAB/drill.json"

rm -rf "$LAB/repo-gap" && cp -a "$LAB/repo" "$LAB/repo-gap"
SEG=$(ls "$LAB/repo-gap/$ARCH" | grep -v backup | sort | tail -2 | head -1)
shot wal-gap \
  "rm $LAB/repo-gap/$ARCH/${SEG:0:24}-*" \
  "restoric assess pgbackrest --repo $LAB/repo-gap --stanza shop --config $CONF --drill $LAB/drill.json"

shot breakage \
  "restoric assess pgbackrest --repo $LAB/repo-rot --stanza shop --config $CONF --color always | grep -E 'READY|FAIL'" \
  "restoric assess dump --file $LAB/shop.dump --color always | grep -E 'READY|FAIL|L02'" \
  "restoric assess dump --file $LAB/truncated.dump --globals $LAB/globals.sql --color always | grep -E 'READY|FAIL'" \
  "restoric assess snapshot --manifest $LAB/quickstart/snapshots/split.json --color always | grep -E 'READY|FAIL'" \
  "restoric assess snapshot --manifest $LAB/quickstart/snapshots/missing-wal.json --color always | grep -E 'READY|FAIL'"
