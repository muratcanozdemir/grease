# grease — developer task runner.
#
# The `check` target reproduces locally exactly what CI gates on, so "passes on
# my machine" and "passes in CI" mean the same thing. `snapshot` runs the same
# GoReleaser config as the release workflow.

BINARY      := grease
PKG         := github.com/muratcanozdemir/grease
BUILDINFO   := $(PKG)/internal/buildinfo
VERSION     := $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT      := $(shell git rev-parse --short HEAD 2>/dev/null || echo none)
DATE        := $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS     := -s -w \
	-X $(BUILDINFO).Version=$(VERSION) \
	-X $(BUILDINFO).Commit=$(COMMIT) \
	-X $(BUILDINFO).Date=$(DATE)

.PHONY: all
all: check build

# --- local quality bar (mirrors CI) ---------------------------------------

.PHONY: check
check: fmt-check vet fix-check test audit

.PHONY: fmt
fmt:
	gofmt -w .

.PHONY: fmt-check
fmt-check:
	@unformatted="$$(gofmt -l .)"; \
	if [ -n "$$unformatted" ]; then \
		echo "not gofmt-clean:"; echo "$$unformatted"; exit 1; \
	fi

.PHONY: vet
vet:
	go vet ./...

.PHONY: fix
fix:
	go fix ./...

.PHONY: fix-check
fix-check:
	@diff="$$(go fix -diff ./...)"; \
	if [ -n "$$diff" ]; then echo "$$diff"; echo "run 'make fix'"; exit 1; fi

.PHONY: lint
lint:
	go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0 run ./...

.PHONY: docs
docs:
	go run ./tools/docgen -out site

.PHONY: test
test:
	go test -race -count=1 -coverprofile=coverage.out ./...
	@go tool cover -func=coverage.out | tail -1

.PHONY: audit
audit: lint
	go run golang.org/x/vuln/cmd/govulncheck@v1.10.0 ./...

# --- build ------------------------------------------------------------------

.PHONY: build
build:
	go build -trimpath -ldflags '$(LDFLAGS)' -o $(BINARY) ./cmd/grease

# Rehearse a release into dist/ without publishing. Needs goreleaser and
# cyclonedx-gomod on PATH.
.PHONY: snapshot
snapshot:
	goreleaser release --snapshot --clean

# --- maintenance ------------------------------------------------------------

.PHONY: pin-actions
pin-actions:
	./scripts/pin-actions.sh

.PHONY: tidy
tidy:
	go mod tidy

.PHONY: clean
clean:
	rm -rf dist $(BINARY) coverage.out