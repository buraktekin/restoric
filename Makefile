GO ?= go
GOLANGCI_LINT ?= golangci-lint
BINARY ?= restoric
BIN_DIR ?= bin
GOCACHE ?= $(CURDIR)/.cache/go-build
GOLANGCI_LINT_CACHE ?= $(CURDIR)/.cache/golangci-lint

export GOCACHE
export GOLANGCI_LINT_CACHE

.PHONY: build
build:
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

.PHONY: clean
clean:
	rm -rf $(BIN_DIR) coverage.out .cache
