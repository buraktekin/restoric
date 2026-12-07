# ADR 0001: Assess recovery points, not individual artifacts

- Status: Proposed
- Date: 2026-11-07

## Context

Restoric must support classic physical backups, logical dumps and storage
snapshots. Most real restore failures are not a broken file; they are a
broken *combination*: a base backup without the WAL to reach consistency, a
dump without roles, a snapshot of the data volume taken a few seconds apart
from the `pg_wal` volume.

## Decision

The unit of assessment is the `RecoveryPoint`: the complete set of artifacts
required to restore a cluster to a specific target, plus that target.
Collectors produce artifacts; the engine assembles recovery points
deterministically (stable ordering by LSN, then artifact ID). Users ask
"assess the latest recovery point", "assess PITR to T", or "assess snapshot
set X"; they never assess a lone file.

## Consequences

- One model covers all three backup families; the family only changes which
  rules apply.
- Snapshot sets must be modelled as multi-volume groups from day one.
- WAL continuity becomes a core engine responsibility, not an add-on.
