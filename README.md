# Restoric

Restoric is an explainable PostgreSQL Backup Restore Readiness Assessment
Platform.

It evaluates PostgreSQL backups and produces deterministic, evidence-based
assessments of their recoverability before disaster strikes.

Restoric does not perform backups or restores.

Its purpose is to answer one question:

> Can this backup be restored with confidence?

## Requirements

- Go 1.25 or newer
- `golangci-lint` 2.8 or newer
- `make`

## Getting Started

```sh
git clone https://github.com/buraktekin/restoric.git
cd restoric
make test
```

## Development

```sh
make build
make test
make vet
make lint
```

## Repository Layout

- `cmd/restoric`: application entry point.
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
