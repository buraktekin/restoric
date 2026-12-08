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

# Coverage counts every package's statements exercised by any test.
COVERAGE_MIN ?= 90
.PHONY: coverage
coverage:
	$(GO) test -race -coverpkg=./... -coverprofile=coverage.out ./...
	$(GO) tool cover -func=coverage.out | tail -1

# coverage-check fails when total coverage drops below COVERAGE_MIN percent.
.PHONY: coverage-check
coverage-check: coverage
	@total=$$($(GO) tool cover -func=coverage.out | awk '/^total:/ {sub("%","",$$3); print $$3}'); \
	echo "coverage $$total% (minimum $(COVERAGE_MIN)%)"; \
	awk -v t="$$total" -v m="$(COVERAGE_MIN)" 'BEGIN { exit (t+0 >= m+0) ? 0 : 1 }'

# Regenerate report golden files after an intended output change.
.PHONY: golden-update
golden-update:
	$(GO) test ./internal/assessment/engine -run Golden -update

# Run every fuzz target for FUZZTIME each.
FUZZTIME ?= 30s
FUZZ_TARGETS = internal/wal:FuzzParseSegment internal/wal:FuzzParseLSN \
	internal/collectors/drill:FuzzParse internal/collectors/snapshot:FuzzManifest \
	internal/collectors/pgbackrest:FuzzParseINI internal/collectors/pgdump:FuzzPlainDumpParsing
.PHONY: fuzz
fuzz:
	@for t in $(FUZZ_TARGETS); do pkg=$${t%%:*}; fn=$${t##*:}; \
		echo "== $$fn"; $(GO) test ./$$pkg -run='^$$' -fuzz="^$$fn$$" -fuzztime=$(FUZZTIME) || exit 1; done

# Docker lab for one PostgreSQL major: make lab-test PG=17
PG ?= 18
.PHONY: lab-image
lab-image:
	docker build --build-arg PG_MAJOR=$(PG) -t restoric-lab:$(PG) -f examples/quickstart/Dockerfile .

.PHONY: lab-test
lab-test: lab-image
	docker run --rm --hostname restoric-lab restoric-lab:$(PG) lab.sh all
	docker run --rm --user root -v "$(CURDIR):/src:ro" restoric-lab:$(PG) \
		env RESTORIC_BIN=/usr/local/bin/restoric /src/scripts/e2e-lab.sh

.PHONY: check
check: fmt-check vet lint coverage-check

.PHONY: all
all: check build

.PHONY: clean
clean:
	rm -rf $(BIN_DIR) coverage.out
