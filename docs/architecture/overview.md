# Restoric Architecture Overview

- Status: Proposed
- Related ADRs: ADR-0001, ADR-0002, ADR-0003

## The question, made precise

"Can this backup be restored with confidence?" is answered per **recovery
point**, not per file. A recovery point is everything you would need to bring a
cluster back to one moment:

| Backup family      | A recovery point is                                                                 |
|--------------------|-------------------------------------------------------------------------------------|
| Physical (classic) | base backup (pg_basebackup / pgBackRest / Barman / WAL-G) + every WAL segment from its start LSN to the target LSN + timeline history files |
| Logical            | pg_dump archive + globals (roles, tablespaces from `pg_dumpall --globals-only`)     |
| Storage snapshot   | the full set of volume snapshots (data dir, `pg_wal`, every tablespace) + optional WAL archive for roll-forward |

A perfect base backup with one missing WAL segment is an unrestorable PITR
target. A perfect pg_dump without roles fails on the first `ALTER ... OWNER`.
Assessing artifacts in isolation hides exactly the failures that matter.

## Pipeline

```
 collectors ──► evidence store ──► rule engine ──► assessment ──► report
 (read-only)    (immutable,        (pure function:  (findings,      (JSON, text;
                 content-hashed)    evidence +       assurance,      versioned schema)
                                    ruleset + as_of) gaps)
```

1. **Collectors** read backup metadata from a source (pgBackRest `info`, WAL-G
   `backup-list`, Barman, object storage listings, cloud snapshot APIs,
   `pg_verifybackup`, `pg_restore --list`). They never modify anything and
   never decide anything. Output: `Evidence` records.
2. **Evidence store** keeps every record with its source, collection time,
   collector version and a content hash. Assessments reference evidence by hash
   so any report can be replayed.
3. **Rule engine** is a pure function:
   `Assess(recoveryPoint, evidence[], ruleset, asOf) -> Assessment`.
   No clock, network or filesystem access inside the engine; `asOf` is an
   input. This is what makes results deterministic and reproducible.
4. **Report** renders the assessment. JSON is the contract; text is a view.

## Domain entities (`internal/domain`, per the Domain Rule)

- `Artifact` — one stored thing. `Kind`: `physical_base`, `wal_range`,
  `logical_dump`, `globals_dump`, `volume_snapshot`. Carries identity (backup
  label / snapshot ID / object key), LSN range or timestamp, PG major version,
  system identifier.
- `RecoveryPoint` — a named set of artifacts plus a target (LSN, timestamp,
  or "end of backup"). Built by the engine from artifacts, never by hand.
- `Evidence` — `{ID (hash), Kind, Subject (artifact or recovery point),
  Source, CollectedAt, CollectorVersion, Payload}`.
- `Rule` — `{ID, Version, FailureMode, Requires []EvidenceKind, Evaluate}`.
- `Finding` — `{RuleID, RuleVersion, Result: pass|fail|unknown, EvidenceIDs,
  Explanation}`. `unknown` is never treated as `pass`.
- `Assessment` — `{RecoveryPoint, AsOf, RulesetVersion, Findings,
  AssuranceLevel, Confidence, Verdict, Gaps}`.

## Failure modes the rules must cover

Rules are organised by the failure mode they rule out. A recovery point can
only reach a given assurance level when every failure mode required at that
level has a `pass` finding.

**All families**
- F01 Artifact missing, truncated, or checksum mismatch
- F02 Encryption key / KMS access unavailable to the restore principal
- F03 Retention or lifecycle policy will delete the artifact before the RPO window ends
- F04 Target PostgreSQL major version or required extension binaries unavailable
- F05 Restore has never been proven for this pipeline (no drill evidence)

**Physical**
- P01 `backup_label` / `backup_manifest` missing or inconsistent
- P02 `pg_verifybackup` fails (PG13+) or was not run
- P03 WAL gap between base start LSN and backup stop LSN (backup not consistent)
- P04 WAL gap between stop LSN and the PITR target
- P05 Timeline history file missing for a timeline switch on the path
- P06 Tablespace map / symlinks not captured
- P07 System identifier mismatch between base backup and WAL
- P08 Archived WAL segment corrupted (SHA1 or decompression failure)

**Logical**
- L01 `pg_restore --list` cannot read the TOC
- L02 Globals (roles, memberships, tablespaces) not captured
- L03 Dump taken from a newer PG major than the restore target
- L04 Extensions referenced in the TOC not available on the target

**Snapshot**
- S01 Not all volumes captured (data, `pg_wal`, every tablespace)
- S02 Volumes not captured atomically (no consistency group / crash-consistent
  point), and no `pg_backup_start`/`pg_backup_stop` bracket
- S03 Snapshot not in completed state
- S04 Restore depends on crash recovery but `pg_wal` was not in the same atomic set (implemented as part of S01 + S02 in v0.0.1)
- S05 Roll-forward requested but WAL archive does not start at or before the snapshot point

S01, S02 and S04 are the most common silent killers of snapshot-based
recovery and must be first-class rules, not advisories.

## Package layout (trimmed)

The scaffold currently has eleven placeholder packages. Several overlap
(`collectors` vs `providers`, `evidence` vs `catalog`) and `events`, `policy`,
`api`, `shared`, `restoric-server` have no consumer yet. Proposed:

```
internal/domain        entities only
internal/collectors    one subpackage per source: pgbackrest, walg, pgdump, ebs, ...
internal/evidence      store + hashing
internal/rules         rule definitions, grouped by family
internal/engine        recovery-point builder + Assess()
internal/report        JSON (versioned schema) + text renderer
cmd/restoric           CLI
```

Add the others back when a concrete use appears, via ADR.

## Delivery order

1. `domain` + `engine` + `report` with in-memory fixtures in `testdata/`.
   Golden-file tests prove determinism (same fixture → byte-identical JSON).
2. pgBackRest collector + physical rules (P01–P07). Highest value per effort.
3. Snapshot collector for one provider + S01–S05.
4. Logical collector + L01–L04.
5. Restore-drill evidence ingestion (ADR-0003) — unlocks assurance level 4.
