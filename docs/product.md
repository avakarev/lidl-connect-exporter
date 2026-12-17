# Product

## What it is

`lidl-connect-exporter` is a Prometheus exporter for LIDL Connect prepaid SIM cards.
It logs into the LIDL Connect customer API with each configured SIM's MSISDN and password,
periodically fetches billing and usage data, and exposes it as Prometheus metrics labelled by account name.

## Users

Self-hosters who run Prometheus/Grafana (typically in a homelab via Docker or docker-compose)
and want to monitor their own LIDL Connect SIM(s): remaining data, balance, tariff cost,
and when the current package expires.

## What it exports

| Area         | Metrics                                                              | Refresh   |
| ------------ | -------------------------------------------------------------------- | --------- |
| Balance      | `lidl_connect_balance{account}` (EUR)                                | 30 min    |
| Tariff       | `lidl_connect_booked_tariff_fee{account,name}` (EUR)                 | 1 h       |
| Consumptions | `lidl_connect_consumption_{consumed,left,max,expires_in_sec}{account,unit,type}` | 5 min |
| Polling      | `lidl_connect_last_success_timestamp_seconds{account,source}` (0 until the first success) | per source |

Several SIMs are tracked by one instance. Each account has a user-chosen name, exported as the `account` label;
credentials are never exported or logged.

The authoritative list of metrics, labels and env vars is in [README.md](../README.md).

## Distribution

- Docker image `ghcr.io/avakarev/lidl-connect-exporter`, multi-arch (amd64, arm64), published on GitHub release.
- Configured only via environment variables.
- `cmd/cli` is a developer tool for inspecting raw API responses; it is not shipped in the image.

## Principles

- Read-only: the exporter never changes anything on the account.
- Low footprint: single static binary on `scratch`, minimal dependencies.
- Gentle on the upstream API: poll at fixed, modest intervals; Prometheus scrapes are served from cached values, never trigger API calls.
- Metric names and labels are a stable contract.

## Non-goals

- Not an official LIDL product; the API is unofficial and may change without notice.
- No alerting, dashboards, or history: that is Prometheus/Grafana's job.
- No account management (top-ups, booking options, changing tariffs).
