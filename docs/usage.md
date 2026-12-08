# Restoric usage (v0.0.1)

## Commands

| Command | Purpose |
| --- | --- |
| `restoric assess pgbackrest` | Assess the latest (or `--set`) pgBackRest backup plus all archived WAL on its timeline |
| `restoric assess dump` | Assess a `pg_dump` / `pg_dumpall` output |
| `restoric assess snapshot` | Assess a volume snapshot set |
| `restoric replay --evidence FILE` | Re-assess a saved evidence bundle deterministically |
| `restoric drill sign / verify` | Sign or check a `restoric.drill/v1` record with `$RESTORIC_DRILL_KEY` |

Common flags: `--drill` (repeatable), `--pg-bin` (repeatable), `--target-version`,
`--threshold` (default 0.99), `--drill-max-age` (default 168h), `--format text|json`,
`--color auto|always|never` (default auto: colour only in a terminal, off when
`NO_COLOR` is set), `--save-evidence`, `--as-of`.

New to Restoric? Start with the [hands-on walkthrough](walkthrough.md).

## Reading the text report

Each finding leads with what Restoric found; the dimmed line below names the
failure mode the rule guards against. `PASS` means the risk was ruled out,
`FAIL` means it was found, `??` means Restoric could not check it (which never
counts as a pass). "next steps" lists one line per distinct fix and the rules
it resolves.

## Assurance levels

A level is reached only when every rule at or below it passes. `unknown` never
passes. Ceilings are policy, not measured probabilities.

| Level | Name | Ceiling |
| --- | --- | --- |
| 1 | Present | 50% |
| 2 | Structurally sound | 80% |
| 3 | Integrity verified | 90% |
| 4 | Restore proven | 97% |
| 5 | Data verified | 99.5% |

## Rules

| ID | Level | Family | Rules out |
| --- | --- | --- | --- |
| F01 | 1 | all | Artifact missing, empty, unrecognised or flagged failed |
| P01 | 1 | physical | `backup.manifest` missing or disagreeing with `backup.info` |
| P03 | 2 | physical | WAL between backup start and stop missing (backup can never be consistent) |
| P04 | 2 | physical | WAL gap between backup stop and the latest archived segment |
| P05 | 2 | physical | Missing timeline history; later timelines are reported as unknown |
| P07 | 2 | physical | WAL headers carry a different system identifier (unknown when a header can't be read, e.g. lz4/zstd) |
| F03 | 2 | physical | Retention unset or unknown (needs `--config`) |
| P02 | 3 | physical | Repository file missing or not matching its manifest checksum |
| P08 | 3 | physical | Archived WAL segment fails its SHA1 or decompression (unknown for lz4/zstd, which Restoric can't decompress yet) |
| F02 | 3 | physical, snapshot | Encryption key unavailable to the restore |
| F04 | 3 | physical, snapshot | Matching PostgreSQL major unavailable on the restore host |
| L01 | 2 | logical | Unreadable TOC (archives) or missing completion footer (plain, incl. `\restrict` pairing) |
| L02 | 2 | logical | Roles not captured (needs `--globals` unless the dump contains `CREATE ROLE`) |
| L03 | 2 | logical | Dump from a newer major than the restore target |
| L05 | 3 | logical | `pg_restore` cannot read all data to `/dev/null` |
| L06 | 3 | logical | No `.sha256` sidecar, or it does not match |
| L04 | 3 | logical | Extensions used by the dump not installed on the restore host |
| S01 | 2 | snapshot | Expected volumes (data, wal, tablespaces) not all captured |
| S02 | 2 | snapshot | Multi-volume crash-consistent set without a consistency group |
| S05 | 2 | snapshot | Online (backup API) snapshot without assessed WAL (unknown in v0.0.1) |
| S03 | 3 | snapshot | A snapshot is not ready to use |
| F05a | 4 | all | No fresh, signed drill that restored this exact base artifact |
| F05b | 5 | all | Drill did not pass `amcheck` and `full_read` (plus any custom checks) |

## Snapshot manifest (`restoric.snapshotset/v1`)

```json
{"schema":"restoric.snapshotset/v1","cluster":"pg-main","name":"nightly","method":"crash_consistent",
 "consistency_group":true,"pg_version":"16","expected_roles":["data","wal"],
 "volumes":[{"role":"data","name":"pg-main-1","id":"snap-0a1","ready":true,
             "created_at":"2026-11-07T02:00:00Z","encrypted":true,"key_accessible":true}]}
```

`method` is `backup_api`, `crash_consistent` or `cold`. Roles are `data`, `wal`
or `tablespace:<name>`.

## Drill runners

- `scripts/drill-pgbackrest.sh STANZA [SET]`: restores into a sandbox with
  `archive_mode=off`, waits for promotion, runs `amcheck` on every btree index
  with `heapallindexed`, reads everything with `pg_dumpall`, runs `CHECKS_SQL`.
- `scripts/drill-pgdump.sh DUMP [GLOBALS]`: restores into a throwaway cluster
  with stop-on-error, then the same validations.

Each prints a signed record. `CHECKS_SQL` points to a file with one query per
line, each of which must return `t`; for `drill-pgbackrest.sh`, `CHECKS_DB`
picks the database they run in (default `postgres`). Keep `RESTORIC_DRILL_KEY` out of the repository and
away from hosts that should not vouch for restores.
