# Restoric

Restoric is an explainable PostgreSQL Backup Restore Readiness Assessment
Platform.

It evaluates PostgreSQL backups and produces deterministic, evidence-based
assessments of their recoverability before disaster strikes.

Restoric does not perform backups or restores.

Its purpose is to answer one question:

> Can this backup be restored with confidence?

## Status: v0.0.1 (private MVP)

Supported recovery points:

| Backup family | Source | Max level without drill | With signed drill |
| --- | --- | --- | --- |
| Physical | pgBackRest repository on a POSIX filesystem | 3 (90%) | 5 (99.5%) |
| Logical | `pg_dump` custom, directory, tar or plain SQL | 3 (90%) | 5 (99.5%) |
| Snapshot | Restoric manifest or CNPG `VolumeSnapshot` JSON | 3 (90%) | 5 (99.5%), no runner yet |

Confidence is earned through assurance levels (ADR-0002). Restoric never
restores; levels 4 and 5 require a signed drill record from an external runner
(ADR-0003). Reference runners live in `scripts/`.

## Quick start

```sh
make build

# Physical: pgBackRest
bin/restoric assess pgbackrest --repo /var/lib/pgbackrest --stanza main \
  --config /etc/pgbackrest.conf

# Logical: pg_dump (+ globals, + optional dump.sha256 sidecar)
bin/restoric assess dump --file app.dump --globals globals.sql

# Snapshot: provider-neutral manifest or CloudNativePG VolumeSnapshots
bin/restoric assess snapshot --manifest snapshotset.json
kubectl get volumesnapshot -o json > vs.json
bin/restoric assess snapshot --k8s vs.json --backup pg-main-20261107 \
  --method backup_api --pg-version 16 --expect-roles data,wal
```

Reaching 99%: run a drill, then pass the signed record.

```sh
export RESTORIC_DRILL_KEY=$(openssl rand -base64 32)   # keep it secret
REPO_PATH=/var/lib/pgbackrest scripts/drill-pgbackrest.sh main > drill.json
bin/restoric assess pgbackrest --repo /var/lib/pgbackrest --stanza main \
  --config /etc/pgbackrest.conf --drill drill.json
```

Exit codes: `0` READY, `1` NOT_READY, `2` error. Use `--format json` for the
versioned report (`restoric.assessment/v1`) and `--save-evidence` to keep an
evidence bundle that `restoric replay` re-assesses byte-identically.

See [docs/usage.md](docs/usage.md) for every rule and flag, and
[docs/limitations.md](docs/limitations.md) for what v0.0.1 does not cover.

## Requirements

- Go 1.25 or newer, `make`, `golangci-lint` 2.8 or newer for `make lint`
- On the assessing host: read access to the repository or dump;
  `pg_restore` for archive dumps; PostgreSQL binaries to check restore-host fit

## Development

```sh
make check                 # fmt-check, vet, lint, test
sudo scripts/e2e-lab.sh    # real PostgreSQL + pgBackRest lab, 18 scenarios
```

## Repository Layout

- `cmd/restoric`: CLI entry point.
- `internal/assessment`: evidence contract, rules, engine, reports.
- `internal/collectors`: read-only collectors (pgbackrest, pgdump, snapshot, env, drill).
- `cmd/restoric-server`: future server entry point.
- `internal`: private application packages.
- `pkg`: public packages, if the project later exposes reusable APIs.
- `configs`: configuration examples and defaults.
- `docs/adr`: architecture decision records.
- `docs/architecture`: architecture notes and diagrams.
- `docs/engineering`: engineering practices and project conventions.
- `docs/postgres`: PostgreSQL-specific notes.
- `docs/roadmap`: planning documents.
- `scripts`: helper scripts.
- `testdata`: test fixtures and sample inputs.

## License

Restoric is licensed under the Apache License, Version 2.0.
