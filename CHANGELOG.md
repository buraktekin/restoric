# Changelog

## Unreleased

- Tested on PostgreSQL 14, 15, 16, 17, 18 and 19 with pgBackRest 2.60 on every
  pull request, push to `main` and nightly. The lab image takes `PG_MAJOR`.
- Fix: the WAL segment size comes from segment headers; non-default
  `--wal-segsize` clusters were assessed with 16 MiB arithmetic.
- Fix: lz4/zstd WAL that Restoric can't decompress is `unknown`, not reported
  as corrupt. P07 checks a segment's cluster id even when its checksum fails.
  Ruleset 2026.12-v0.0.2 (P07 and P08 at rule version 2).
- Tests: every rule outcome, collectors, CLI, golden reports, 6 fuzz targets,
  coverage gate at 90% (currently 94%); e2e lab grew from 18 to 58
  assertions. CI exposes a single `ci-ok` check.

- Text report: colours (`--color auto|always|never`, honours `NO_COLOR`), a
  confidence bar, findings that lead with the result, deduplicated next steps.
  The JSON report is unchanged.
- `drill-pgbackrest.sh`: `CHECKS_DB` selects the database for custom checks.
- Hands-on walkthrough (`docs/walkthrough.md`) with a Docker lab
  (`examples/quickstart`) and a CI job that runs every step.
- README rewritten with real screenshots; generators in `scripts/screenshots`.

## v0.0.1 (unreleased, private MVP)

- Assessment engine with assurance levels 0 to 5 and a 99% READY gate.
- pgBackRest collector: backup.info and manifest consistency, per-file
  repository checksums, WAL continuity, WAL SHA1 and system-id checks, retention.
- pg_dump collector: format detection, truncation detection including the
  `\restrict` / `\unrestrict` wrapper, full read via `pg_restore`, sidecar
  checksums, globals, extension availability.
- Snapshot collector: provider-neutral manifest and CloudNativePG VolumeSnapshots.
- Signed drill evidence (`restoric.drill/v1`, HMAC-SHA256) and reference drill
  runners for pgBackRest and pg_dump.
- Evidence bundles and deterministic `replay`.
- End-to-end lab: 18 scenarios against real PostgreSQL 16 and pgBackRest 2.50.
