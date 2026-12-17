# lidl-connect-exporter

> Exporter for billing and usage metrics of LIDL Connect SIM cards

## Getting started

There are pre-built docker images, so you can run it

either with docker:

```
docker run --env LCE_ACCOUNT_1=alice=015123456789:password ghcr.io/avakarev/lidl-connect-exporter:latest
```

or with docker-compose:

```
services:
  lidl_connect_exporter:
    image: ghcr.io/avakarev/lidl-connect-exporter:latest
    container_name: lidl-connect-exporter
    expose:
      - 9100
    environment:
      LCE_ACCOUNT_1: "alice=015123456789:password"
      LCE_ACCOUNT_2: "bob=015198765432:password"
```

Prometheus scrapes `/metrics` on port 9100; `/` shows the current status of every account in a browser (see [Endpoints](#endpoints)).

## Configuration

lidl-connect-exporter is configured via environment variables. Its own variables are prefixed with `LCE_` (lidl-connect-exporter);
`TZ` and `LOG_LEVEL` are standard names and stay unprefixed.

| Environment variable       | Description                                    | Required? | Default               | Example                      |
| -------------------------- | ---------------------------------------------- | --------- | --------------------- | ---------------------------- |
| TZ                         | System timezone                                | no        | UTC in the image      | Europe/Berlin                |
| LOG_LEVEL                  | Logging level                                  | no        | info                  | debug                        |
| LCE_ACCOUNT_<ID>           | Account as `name=username:password`, see below | yes       |                       | alice=015123456789:password  |
| LCE_API_HOST               | LIDL Connect API host                          | no        | api.lidl-connect.de   | api.lidl-connect.de          |
| LCE_HTTP_PORT              | HTTP port, see [Endpoints](#endpoints)         | no        | 9100                  | 9100                         |
| LCE_POLL_ENABLED           | Poll in the background, see [Modes](#modes)    | no        | true                  | false                        |

### Accounts

Each SIM is one `LCE_ACCOUNT_<ID>` variable, so the number of accounts is just the number of variables set.
`<ID>` is any non-empty suffix (`1`, `2`, `ALICE`, ...); accounts are polled independently and listed in lexical `<ID>` order (`10` sorts before `2`).

The value is `name=username:password`:

- `name` is exported as the `account` label of every metric. Pick a short alias (`alice`, `work`), not the phone number: it ends up in Prometheus and logs. It can't contain `=` or `:`, must be valid UTF-8 without leading or trailing whitespace, and must differ from the username.
- `username` is the MSISDN / Rufnummer. It can't contain `:`.
- `password` is everything after the first `:`, so it may contain `:`, `=` or `,` without escaping.

At least one account is required. Names and usernames must be unique. Credentials are never exported as metrics or written to logs.
The name-vs-username check is an exact string comparison: it won't catch another spelling of the same number
(`+4915123456789` for username `015123456789`), so don't use the phone number in any form as the name.

A failing account (e.g. a wrong password) doesn't affect the others.
A failed poll is logged and keeps the last values of that data source, so check
`lidl_connect_last_success_timestamp_seconds` (see [Polling](#polling)) to tell stale values from fresh ones.

Upgrading from a single-account release, rename the env vars:

| Removed                                          | Replacement                                |
| ------------------------------------------------ | ------------------------------------------ |
| LIDL_CONNECT_USERNAME, LIDL_CONNECT_PASSWORD     | LCE_ACCOUNT_1=<name>=<username>:<password> |
| LIDL_CONNECT_HOST                                | LCE_API_HOST                               |
| HTTP_PORT                                        | LCE_HTTP_PORT                              |
| METRICS_PATH                                     | none: the path is always `/metrics`        |

### Modes

- `LCE_POLL_ENABLED=true` (default), poll mode: each account's data sources are polled in the background (see [Polling](#polling)). Requests only read the polled data and never call the LIDL Connect API.
- `LCE_POLL_ENABLED=false`, on-demand mode: nothing polls, and nothing is fetched at start-up. A request to `/` or `/api/v1/status` first fetches every data source whose last attempt is older than 5 minutes, then answers. Failed attempts count too, so the API gets at most one request per source and account every 5 minutes, however often the status is requested. `/metrics` answers `503 Service Unavailable`.

The value is parsed as a boolean (`true`/`false`, `1`/`0`, ...); anything else stops the exporter at start-up.

## Endpoints

| Path             | Content                                     |
| ---------------- | ------------------------------------------- |
| `/metrics`       | Prometheus metrics; 503 in on-demand mode   |
| `/`              | Status page for humans (HTML)               |
| `/api/v1/status` | Status as JSON, see [Status API](#status-api) |

All are `GET` (and `HEAD`); other methods get 405, other paths 404.
There is no authentication: the status shows the same data as `/metrics` (account names, balances, tariffs, usage),
never credentials or phone numbers. Don't expose the port beyond a network you trust.

### Status API

`GET /api/v1/status` returns the current state of every account, in the order of [Accounts](#accounts).
Field names and meanings are a public API, like the metric names; the status page's markup is not.

```json
{
  "generated_at": "2026-12-17T21:30:00+01:00",
  "mode": "poll",
  "accounts": [
    {
      "name": "alice",
      "balance": {
        "refresh": { "interval_seconds": 3600, "last_success": "2026-12-17T21:05:12+01:00", "last_failure": null },
        "data": { "amount_cents": 701 }
      },
      "tariff": {
        "refresh": { "interval_seconds": 21600, "last_success": "2026-12-17T18:05:12+01:00", "last_failure": null },
        "data": { "name": "Data S", "fee_cents": 299 }
      },
      "consumptions": {
        "refresh": { "interval_seconds": 1800, "last_success": "2026-12-17T21:05:13+01:00", "last_failure": null },
        "data": [
          { "type": "DATA", "unit": "GB", "consumed": 1.05, "left": 6.68, "max": 7.73, "expires_at": "2027-01-02T00:00:00+01:00" }
        ]
      }
    }
  ]
}
```

- `generated_at`: time of the response. All timestamps are RFC 3339 in the exporter's `TZ`.
- `mode`: `poll` or `on_demand` (see [Modes](#modes)).
- `balance`, `tariff`, `consumptions`: one object per data source, named like the `source` label of the metrics.
  - `refresh.interval_seconds`: the poll interval in poll mode, the maximum age of the data (300) in on-demand mode.
  - `refresh.last_success`, `refresh.last_failure`: time of the last successful and failed fetch, `null` if there was none. Both `null`: the first fetch hasn't happened yet; `last_failure` later than `last_success`: the source is failing. Error details are only logged.
  - `data`: the result of the last successful fetch, `null` until there was one. A failed fetch keeps the previous data.
- Amounts are integer cents (`amount_cents`, `fee_cents`); the metrics export euros.
- `consumptions.data` lists one entry per type and unit (`[]` if there are none). `unit` is the same as the metrics' `unit` label; `expires_at` is `null` if the API's date can't be parsed.

## Prometheus Configuration

Example config:

```
scrape_configs:
  - job_name: lidl_connect
    static_configs:
      - targets: ['lidl_connect_exporter:9100']
```

## Metrics

### Balance

| Name                              | Type             | Labels         | Description                 |
| --------------------------------- | ---------------- | -------------- | --------------------------- |
| lidl_connect_balance              | gauge            | [account]      | The state of the balance    |

Example:

```
# HELP lidl_connect_balance The state of the balance
# TYPE lidl_connect_balance gauge
lidl_connect_balance{account="alice"} 7.01
lidl_connect_balance{account="bob"} 12.5
```

### Booked Tariff Fee

| Name                              | Type             | Labels         | Description                 |
| --------------------------------- | ---------------- | -------------- | --------------------------- |
| lidl_connect_booked_tariff_fee    | gauge            | [account, name] | Booked tariff fee          |

Example:

```
# HELP lidl_connect_booked_tariff_fee Booked tariff fee
# TYPE lidl_connect_booked_tariff_fee gauge
lidl_connect_booked_tariff_fee{account="alice",name="Data S"} 2.99
```

### Consumptions

| Name                                    | Type             | Labels         | Description                            |
| --------------------------------------- | ---------------- | -------------- | -------------------------------------- |
| lidl_connect_consumption_consumed       | gauge            | [account, unit, type] | Consumption volume consumed            |
| lidl_connect_consumption_left           | gauge            | [account, unit, type] | Consumption volume left                |
| lidl_connect_consumption_max            | gauge            | [account, unit, type] | Consumption volume max                 |
| lidl_connect_consumption_expires_in_sec | gauge            | [account, unit, type] | Consumption expiration time in seconds |

Example:

```
# HELP lidl_connect_consumption_consumed Consumption consumed
# TYPE lidl_connect_consumption_consumed gauge
lidl_connect_consumption_consumed{account="alice",type="DATA",unit="GB"} 1.1
# HELP lidl_connect_consumption_expires_in_sec Consumption expires in seconds
# TYPE lidl_connect_consumption_expires_in_sec gauge
lidl_connect_consumption_expires_in_sec{account="alice",type="DATA",unit="GB"} 1.247851107573e+06
# HELP lidl_connect_consumption_left Consumption left
# TYPE lidl_connect_consumption_left gauge
lidl_connect_consumption_left{account="alice",type="DATA",unit="GB"} 6.63
# HELP lidl_connect_consumption_max Consumption max
# TYPE lidl_connect_consumption_max gauge
lidl_connect_consumption_max{account="alice",type="DATA",unit="GB"} 7.73
```

### Polling

In poll mode, each account's data sources are polled at start-up and then every 30 min (`consumptions`), 1 h (`balance`) and 6 h (`tariff`).

| Name                                         | Type             | Labels            | Description                                                         |
| -------------------------------------------- | ---------------- | ----------------- | ------------------------------------------------------------------- |
| lidl_connect_last_success_timestamp_seconds  | gauge            | [account, source] | Unix time of the last successful poll, 0 if it hasn't succeeded yet |
| lidl_connect_poll_interval_seconds           | gauge            | [account, source] | Interval between polls of the data source in seconds                |

Every account exports one series per source of each metric from start-up on, so an account that never succeeds shows up as `0` instead of missing.
The label is `source`, not `job`, because Prometheus sets its own `job` label.

Example:

```
# HELP lidl_connect_last_success_timestamp_seconds Unix time of the last successful poll of the data source, 0 if it hasn't succeeded yet
# TYPE lidl_connect_last_success_timestamp_seconds gauge
lidl_connect_last_success_timestamp_seconds{account="alice",source="balance"} 1.7660004e+09
lidl_connect_last_success_timestamp_seconds{account="alice",source="consumptions"} 1.7660004e+09
lidl_connect_last_success_timestamp_seconds{account="alice",source="tariff"} 1.7660004e+09
lidl_connect_last_success_timestamp_seconds{account="bob",source="balance"} 0
lidl_connect_last_success_timestamp_seconds{account="bob",source="consumptions"} 0
lidl_connect_last_success_timestamp_seconds{account="bob",source="tariff"} 0
# HELP lidl_connect_poll_interval_seconds Interval between polls of the data source in seconds
# TYPE lidl_connect_poll_interval_seconds gauge
lidl_connect_poll_interval_seconds{account="alice",source="balance"} 3600
lidl_connect_poll_interval_seconds{account="alice",source="consumptions"} 1800
lidl_connect_poll_interval_seconds{account="alice",source="tariff"} 21600
lidl_connect_poll_interval_seconds{account="bob",source="balance"} 3600
lidl_connect_poll_interval_seconds{account="bob",source="consumptions"} 1800
lidl_connect_poll_interval_seconds{account="bob",source="tariff"} 21600
```

Example alert rule, firing when a source has had no successful poll for twice its interval.
Both metrics have the same labels, so the series match one-to-one:

```
- alert: LidlConnectPollingStale
  expr: time() - lidl_connect_last_success_timestamp_seconds > 2 * lidl_connect_poll_interval_seconds
  for: 5m
```


## License

`lidl-connect-exporter` is licensed under MIT license. (see [LICENSE](./LICENSE))
