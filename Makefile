GO ?= go
GOLANGCI_LINT ?= golangci-lint
BINARY ?= restoric
BIN_DIR ?= bin
GOCACHE ?= $(CURDIR)/.cache/go-build
GOMODCACHE ?= $(CURDIR)/.cache/go-mod
GOLANGCI_LINT_CACHE ?= $(CURDIR)/.cache/golangci-lint

export GOCACHE
export GOMODCACHE
export GOLANGCI_LINT_CACHE

.PHONY: build
build:
	mkdir -p $(BIN_DIR)
	$(GO) build -o $(BIN_DIR)/$(BINARY) ./cmd/restoric

.PHONY: test
test:
	$(GO) test ./...

.PHONY: vet
vet:
	$(GO) vet ./...

.PHONY: lint
lint:
	$(GOLANGCI_LINT) run ./...

.PHONY: fmt
fmt:
	$(GO) fmt ./...

.PHONY: coverage
coverage:
	$(GO) test -coverprofile=coverage.out ./...
	$(GO) tool cover -func=coverage.out

.PHONY: check
check: fmt vet lint test

.PHONY: all
all: check build

.PHONY: clean
clean:
	rm -rf $(BIN_DIR) coverage.out .cache
