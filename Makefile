GO_META_MOD := github.com/avakarev/go-util/buildmeta

# The Go packages to lint and test.
GO_PKGS := ./cmd/... ./internal/...

LDFLAGS += -s -w
LDFLAGS += -X ${GO_META_MOD}.Commit=${GITHUB_SHA}
LDFLAGS += -X ${GO_META_MOD}.Ref=${GITHUB_REF}
LDFLAGS += -X ${GO_META_MOD}.BuildTimeUTC=$(shell date -u +"%Y-%m-%dT%H:%M:%SZ")

ifneq (,$(wildcard .env))
include .env
endif

lint-install:
	@go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0
.PHONY: lint-install

lint:
	@echo ">> Running golangci-lint..."
	@golangci-lint version
	@golangci-lint run $(GO_PKGS)
.PHONY: lint

# Applies the formatters lint enforces (gofmt, goimports).
fmt:
	@echo ">> Formatting Go code..."
	@golangci-lint fmt $(GO_PKGS)
.PHONY: fmt

test:
	@echo ">> Running tests..."
	@go test -v -race $(GO_PKGS)
.PHONY: test

ci: lint test
.PHONY: ci

build:
	@echo ">> Building ./bin/server..."
	@CGO_ENABLED=0 go build -trimpath -ldflags '${LDFLAGS}' -o ./bin/server ./cmd/server
.PHONY: build

dev: build
	@./bin/server
.PHONY: dev

# Fetches every account's data live once and prints it; loads credentials from .env.
status:
	@go run ./cmd/status
.PHONY: status
