# Restoric

Restoric is an early-stage Go project. This repository currently contains the
project scaffold, development tooling, and contribution policies only.

No domain model or business logic has been implemented yet.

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

## Development Commands

```sh
make build
make test
make vet
make lint
```

## Repository Layout

- `cmd/restoric`: application entry point.
- `internal`: private application packages.
- `pkg`: public packages, if the project later exposes reusable APIs.
- `docs/adr`: architecture decision records.
- `scripts`: helper scripts.
- `test`: external test fixtures and integration test assets.

## License

Restoric is licensed under the Apache License, Version 2.0.
