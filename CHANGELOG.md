# Changelog

## Unreleased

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
