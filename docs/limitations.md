# Known limitations of v0.0.1

Restoric is honest about what it has not checked: each item below shows up as
`unknown` or is out of scope, and never as a pass.

- pgBackRest: POSIX repositories only (no S3, Azure, GCS yet); no encrypted
  repositories; no repository bundling or block incremental; gz and bz2 WAL
  verification only (lz4 and zst segments are listed but not checksummed).
- Timelines: recovery is assessed along the backup's timeline. If later
  timelines exist, P05 reports `unknown`.
- Archive lag: WAL not yet archived is invisible to Restoric. The lab showed
  this directly: a committed insert whose WAL was still unarchived was absent
  after restore. A live-cluster check is planned.
- Snapshots: no snapshot drill runner; online (`backup_api`) snapshots stop at
  level 1 until WAL coverage can be assessed; the CloudNativePG label mapping
  (`cnpg.io/backupName`, `cnpg.io/pvcRole`) is tested with fixtures only, not
  against a live cluster.
- WAL-G and Barman: not supported yet.
- Drill signatures use a shared HMAC key; asymmetric signatures are planned.
- Performance: every WAL segment from the backup start is decompressed and
  hashed. Large archives will be slow; sampling and caching are planned.
- Confidence ceilings are policy (ADR-0002), not calibrated probabilities.
