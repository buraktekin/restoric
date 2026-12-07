# ADR 0003: Accept restore drills as evidence; do not perform restores

- Status: Proposed
- Date: 2026-11-07

## Context

AGENTS.md states Restoric does not perform restores. ADR-0002 makes levels 4
and 5 (and therefore ≥99%) depend on a restore actually having succeeded.
Without restore evidence, no amount of metadata inspection can honestly
exceed roughly 90%: metadata cannot detect corrupted pages, broken
extensions, or a restore principal lacking permissions.

## Decision

Restoric keeps its non-goal and instead defines a **restore drill evidence
schema**. An external runner (CI job, Kubernetes job, a future optional
`restoric-drill` companion) restores into a sandbox and submits a signed
record:

```json
{
  "schema": "restoric.drill/v1",
  "recovery_point_hash": "sha256:...",
  "target": {"type": "lsn", "value": "0/5A000028"},
  "started_at": "...", "finished_at": "...",
  "pg_version": "17.2", "extensions": ["pgcrypto 1.3"],
  "reached_consistency": true,
  "server_accepted_connections": true,
  "validations": [
    {"check": "amcheck", "result": "pass", "relations": 412},
    {"check": "full_read", "result": "pass"},
    {"check": "row_counts", "result": "pass", "tables": 87, "tolerance": 0}
  ],
  "runner": {"name": "...", "version": "..."},
  "signature": "..."
}
```

Implementation note (v0.0.1): the binding field is `base_hash`, the SHA-256
of the base artifact (pgBackRest `backup.manifest`, the dump file, or the
sorted snapshot IDs), because WAL keeps growing after a drill. WAL beyond the
drill's target is covered by levels 2 and 3. Signatures are HMAC-SHA256 with a
shared key (`hmac-sha256:` prefix); asymmetric signatures are planned.

Records whose `base_hash` does not match the assessed recovery
point, that are unsigned, or that are older than the freshness window are
recorded but do not satisfy F05.

## Consequences

- Restoric stays read-only and safe to run against production metadata.
- The 99% path exists but requires real restores somewhere.
- The drill schema is a public contract and falls under the backward
  compatibility policy.
