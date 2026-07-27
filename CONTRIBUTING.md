# Contributing

Thank you for considering a contribution to Restoric.

## Getting Started

1. Install Go 1.25 or newer.
2. Install `golangci-lint` 2.8 or newer.
3. Clone the repository.
4. Run `make test` to verify your environment.

## Development Workflow

Before opening a pull request, run:

```sh
make build
make test
make vet
make lint
```

Keep changes focused and include tests with behavior changes. Architectural
decisions that affect future contributors should be recorded as ADRs in
`docs/adr`.

## Pull Requests

Pull requests should describe the problem, the chosen approach, and any relevant
tradeoffs. CI must pass before a change is merged.
