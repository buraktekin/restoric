# Changelog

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
