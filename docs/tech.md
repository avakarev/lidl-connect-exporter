# Tech

## Stack

- Go (version in `go.mod`), static binary (`CGO_ENABLED=0`) on a `scratch` image.
- `prometheus/client_golang` for metrics, `go-co-op/gocron/v2` for scheduling, `rs/zerolog` for logging.
- `github.com/avakarev/go-util` for env, http, logging, time and test helpers.

## Conventions

- Only `cmd/` reads the environment (`os.Getenv`, `os.Environ`, `envutil`). Parsing shared by commands lives in `internal/config` and takes the values as arguments (e.g. `config.Clients(os.Environ())`); other `internal/` packages receive typed configuration.
- App env vars are prefixed with `LCE_` (lidl-connect-exporter). `TZ` (Go runtime) and `LOG_LEVEL` (hard-coded in `go-util/zerologutil`) stay unprefixed. Not `LC_`: that's the POSIX locale namespace, and OpenSSH configs commonly forward `LC_*` to remote hosts, which would leak account credentials.
- `main` only sets up logging and calls `run() error`; `log.Fatal` exits without running deferred calls, so cleanup belongs in `run`.
- Exported identifiers have doc comments; packages have a package comment (enforced by golangci-lint's revive).
- Wrap errors with `%w` and context; return `nil` values alongside non-nil errors.
- Do not depend on evaluation order in `return f(x), g()` style statements; call, check the error, then return.
- Never log credentials or tokens.

## Testing

- Table-driven tests in `_test` packages, `httpmock` with JSON fixtures in `internal/lidlconnect/test/fixtures/`. No real network calls.
- Metric tests register a `Recorder` on a fresh `prometheus.NewRegistry()` and compare with `prometheus/testutil`. No package-level registration (`init`) or global gauges.
- `make ci` runs golangci-lint (govet, revive, staticcheck, gosec, gofmt, goimports; see `.golangci.yml`) and `go test -race`. CI sets `TZ=Europe/Berlin`.

## Build

`make build` embeds commit, ref and build time via ldflags into `go-util/buildmeta`.
