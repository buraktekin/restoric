GO ?= go
GOLANGCI_LINT ?= golangci-lint
BINARY ?= restoric
BIN_DIR ?= bin
.PHONY: build
build:
	mkdir -p $(BIN_DIR)
	$(GO) build -o $(BIN_DIR)/$(BINARY) ./cmd/restoric

.PHONY: test
test:
	$(GO) test -race ./...

.PHONY: vet
vet:
	$(GO) vet ./...

.PHONY: lint
lint:
	$(GOLANGCI_LINT) run ./...

.PHONY: fmt
fmt:
	$(GO) fmt ./...

# fmt-check fails when any file is not gofmt-formatted. Use it in CI;
# `fmt` rewrites files and therefore can never fail.
.PHONY: fmt-check
fmt-check:
	@unformatted="$$(gofmt -l $$(git ls-files '*.go'))"; \
	if [ -n "$$unformatted" ]; then echo "gofmt needed:"; echo "$$unformatted"; exit 1; fi

.PHONY: coverage
coverage:
	$(GO) test -race -coverprofile=coverage.out ./...
	$(GO) tool cover -func=coverage.out

.PHONY: check
check: fmt-check vet lint test

.PHONY: all
all: check build

.PHONY: clean
clean:
	rm -rf $(BIN_DIR) coverage.out
