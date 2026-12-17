# Structure

```
cmd/
  server/            exporter entrypoint (shipped in the image)
  cli/               developer tool: prints raw API responses
internal/
  config/            parses env var values (passed in by cmd/) into typed config: accounts, API clients
  lidlconnect/       LIDL Connect API client
    client.go        Client, HTTP transport
    token.go         login (token fetch)
    graphql.go       GraphQL request/response envelope, generic query helper, 401 retry
    <query>.go       one file per query: response types + Client.GetX
    test/fixtures/   JSON responses used by tests
  metrics/           Recorder (gauges), AccountRecorder (Meter* methods), HTTP server
    series.go        seriesGroup: gap-free replacement of series whose labels come from upstream
  exporter/          polling schedule: wires client calls to AccountRecorder methods
docs/                product, architecture, structure, tech
```

## Where new code goes

- New API query: a file in `internal/lidlconnect/` with the result types, the query string and a `Client.GetX(ctx)` that calls `query[T]` with the caller's context. Keep envelope types unexported. Add a fixture and test.
- New metric: a gauge field on `metrics.Recorder`, created with `newGauge` (which adds the `account` label) and registered in `NewRecorder`, plus an `AccountRecorder.MeterX` method (update it through a `seriesGroup` if its extra labels come from upstream) and a test against a fresh `prometheus.Registry` covering two accounts. Then a `poll(client.GetX, rec.MeterX)` job in `internal/exporter/exporter.go` with a new `metrics.Source` constant (it becomes a `source` label value of the last-success gauge). Update README.
- New env var: read it in `cmd/` only and pass it down as an argument; parsing that both commands need goes in `internal/config`. Update README.

## Dependency direction

- `cmd/server` -> `config`, `exporter`, `metrics`
- `cmd/cli` -> `config`, `lidlconnect`
- `exporter` -> `lidlconnect`, `metrics`
- `config` -> `lidlconnect` (`Account` and `NewClient`: parsing the env format lives in `config`)
- `metrics` -> `lidlconnect` (types only)
- `lidlconnect` imports no other internal package.
