# Known limitations of v0.0.1

Restoric is honest about what it has not checked: each item below shows up as
`unknown` or is out of scope, and never as a pass.

- Versions: tested on PostgreSQL 14 to 19 and pgBackRest 2.60 in CI. Older
  PostgreSQL majors are past community end of life and untested.
- pgBackRest: POSIX repositories only (no S3, Azure, GCS yet); encrypted
  repositories are not supported (their metadata can't be read); bundled or block-incremental backups give
  `unknown` for file checksums (P02).
- Compression: gzip-compressed and uncompressed WAL is fully verified and
  tested. bz2 decompression is implemented but not yet exercised by the test
  suite. lz4 and zstd segments are checked for presence and continuity,
  but their checksums and cluster ids are `unknown` (P07, P08), never
  reported as corrupt. The WAL segment size is read from segment headers, so
  non-default `--wal-segsize` clusters are assessed correctly whenever at
  least one segment is gzip, bz2 or uncompressed; otherwise 16 MiB is assumed
  (recorded as `seg_size_source: default` in the evidence).
- Timelines: recovery is assessed along the backup's timeline. If later
  timelines exist, P05 reports `unknown`.
- Archive lag: WAL not yet archived is invisible to Restoric. The lab showed
  this directly: a committed insert whose WAL was still unarchived was absent
  after restore. A live-cluster check is planned.
- Snapshots: no snapshot drill runner; online (`backup_api`) snapshots stop at
  level 1 until WAL coverage can be assessed; the CloudNativePG label mapping
  (`cnpg.io/backupName`, `cnpg.io/pvcRole`) is tested with fixtures only, not
  against a live cluster.
- pg_dump directory format: there is no checksum sidecar for a directory, so
  L06 stays `unknown` and the assessment stops at 80% even with a drill.
- WAL-G and Barman: not supported yet.
- Drill signatures use a shared HMAC key; asymmetric signatures are planned.
- Performance: every WAL segment from the backup start is decompressed and
  hashed. Large archives will be slow; sampling and caching are planned.
- Confidence ceilings are policy (ADR-0002), not calibrated probabilities.
