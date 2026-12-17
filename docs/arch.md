# Architecture

## Data flow

```
gocron jobs (internal/exporter)
   -> lidlconnect.Client (GraphQL over HTTPS)
   -> metrics.Recorder.ForAccount(name).Meter* (set the account's gauges)
Prometheus scrape -> /metrics (internal/metrics) -> reads gauges only
```

`cmd/server` creates the `Recorder` on `prometheus.DefaultRegisterer`, which is the registry `/metrics` serves (alongside the Go runtime and process collectors). Tests use their own registry.

Scrapes never call the upstream API; they read the last polled values.

## Scheduling

`exporter.NewScheduler` takes one `lidlconnect.Client` per account and registers one job per account and data source, each run once at start-up:

| Job          | Interval |
| ------------ | -------- |
| consumptions | 5 min    |
| balance      | 30 min   |
| tariff       | 1 h      |

A successful job sets `lidl_connect_last_success_timestamp_seconds{account,source}`. A failed job logs the error with its `account` and `source` and keeps the previous gauge values until the next run, so the last-success time is what tells stale values from fresh ones. Before the first run, every account and source is exported at `0`, so an account that never succeeds (e.g. a wrong password) is visible instead of missing. The label is `source` because Prometheus sets its own `job` label on scrape. Accounts are independent: one account's failures don't affect the others.

## Accounts

`config.Clients` (`internal/config`) returns one client per account, all talking to `LCE_API_HOST`; both commands start from it. The accounts come from `config.Accounts`, which builds the account list from `LCE_ACCOUNT_<ID>=name=username:password` env vars (one var per account, in lexical var name order, so `LCE_ACCOUNT_10` comes before `LCE_ACCOUNT_2`). At least one account is required; names and usernames must be unique. A name can't contain `:` or equal its username, so a value missing its name part is rejected instead of leaking credentials into the `account` label. It must also be valid UTF-8 (Prometheus panics on invalid label values) without leading or trailing whitespace. All name rules live in `config`; `lidlconnect.Account.Validate` only checks the credentials login needs. Config errors name the env var but never its credentials; the duplicate-name error also quotes the name, which is exported anyway.

The account name is the only account attribute that leaves the process (as the `account` label and in logs); username and password are used only for login.

## API errors

A request fails on a transport error, a non-200 status, or a GraphQL response with a non-empty `errors` field. Bodies are decoded only on 200, so a non-JSON error page surfaces as its status code. Errors are wrapped per query (`get balance info: ...`), so the job log names the failing call.

## Auth

Each account has its own client and token. The client logs in lazily. A request that returns 401 triggers a token fetch (`/api/token`, password grant), stores it in the `Authorization` header and retries once. The client serializes requests with a mutex because the header is shared by the account's jobs; different accounts poll concurrently. Every request has a 30s timeout and takes a `context.Context`, so the caller can cancel it. Credentials and tokens are never logged.

## Metrics model

All metrics are gauges in the `lidl_connect` namespace with an `account` label first. Amounts from the API are cents and are exported as euros. Jobs record through `Recorder.ForAccount(name)`, which only touches that account's series. Gauges whose extra labels come from upstream (tariff, consumptions) are updated through a `seriesGroup` (`internal/metrics/series.go`): it sets the account's new series first, then deletes the account's series from the previous update that are no longer reported. Series that disappear upstream (e.g. a changed tariff) thus disappear from `/metrics` without affecting other accounts, and a scrape during an update never sees the account's series missing. The group remembers each account's last label values because a `GaugeVec` can't list its series; updates of a group are serialized. The balance and last-success gauges have fixed labels and are simply overwritten. Names and labels are listed in the README.

## Lifecycle

`cmd/server` reads configuration, starts the scheduler, and serves HTTP until SIGINT/SIGTERM, then shuts the server and scheduler down. Jobs take the context gocron passes them and hand it to the client, so scheduler shutdown cancels the requests in flight instead of waiting for them (a cancelled poll is logged at debug level, not as an error).
