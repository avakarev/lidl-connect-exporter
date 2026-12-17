# AGENTS.md

Prometheus exporter for billing and usage metrics of LIDL Connect SIM cards.
Go service: polls the LIDL Connect GraphQL API on a schedule and exposes the results as gauges on `/metrics`.

## Docs

Read the relevant doc before changing code in that area:

- [docs/product.md](docs/product.md) — what the exporter does, for whom, scope and non-goals
- [docs/arch.md](docs/arch.md) — components, data flow, scheduling, auth, metrics model
- [docs/structure.md](docs/structure.md) — package layout and where new code goes
- [docs/tech.md](docs/tech.md) — stack, libraries, coding and testing conventions

`README.md` is the user-facing contract (env vars, metric names, labels). Keep it in sync with any change to them.

## Commands

```sh
make build         # ./bin/server (CGO_ENABLED=0)
make dev           # build and run; loads credentials from .env (see .env.example)
make test          # go test -v -race ./cmd/... ./internal/...
make lint          # golangci-lint (config: .golangci.yml; includes revive, staticcheck, gosec)
make fmt           # golangci-lint fmt (gofmt, goimports)
make ci            # lint + test: must pass before a PR
make lint-install  # install the pinned golangci-lint
```

CI (`.github/workflows/ci.yml`) runs golangci-lint via its action, `make test` with `TZ=Europe/Berlin`, and hadolint on the Dockerfile. GitHub Actions are pinned to commit SHAs; keep the version comment next to each pin. The golangci-lint version is pinned in both the Makefile and `ci.yml`: bump them together.

## Ground rules

- Go version comes from `go.mod`; keep `Dockerfile` and CI in sync with it.
- Prefer `github.com/avakarev/go-util` helpers (env, http, logging, time) over new dependencies.
- Only `cmd/` reads the environment (`os.Getenv`, `os.Environ`, `envutil`). Parsing shared by commands lives in `internal/config` and takes the values as arguments; other `internal/` packages receive typed configuration.
- App env vars are prefixed with `LCE_` (`TZ` and `LOG_LEVEL` are standard and stay unprefixed). Never use `LC_`: it's the locale namespace, which SSH forwards by default.
- Metric names, types and labels are a public API: changing them is a breaking change and must be noted in the release.
- Never log credentials or tokens.
- Tests use `httpmock` with JSON fixtures in `internal/lidlconnect/test/fixtures/`; no real network calls.
