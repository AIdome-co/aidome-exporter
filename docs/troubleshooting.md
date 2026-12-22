# Troubleshooting

Start with the log and with `aidome_exporter_scrape_errors_total`, whose
`reason` says what kind of failure it is.

## It does not start

| Message | Fix |
| --- | --- |
| `no AIdome URL` | Set `AIDOME_URL` or `--aidome.url`. |
| `the AIdome URL uses http` | Use `https://`. |
| `environment variable AIDOME_KEY is empty` | Set the key or a key file. |
| `read key file` | Check the path and that the exporter's user can read it. |
| `holds more than one word` | The file or variable holds more than the key. |

## `aidome_exporter_up` is 0

| `reason` | Cause and fix |
| --- | --- |
| `auth` | The key is wrong, expired or revoked, or is not a Telemetry API key. Create a new one. |
| `network` | No route, DNS, proxy or certificate problem. The log has the error. |
| `http` | AIdome or a proxy in front of it answered with an error status. |
| `rate_limited` | Too many reads with one key. Raise `--poll.interval` or use one exporter per key. |
| `invalid_response` | The answer is not a v1 telemetry document. Check the URL and versions. |
| `key` | The key file disappeared or became unreadable. |

A `404` with reason `http` usually means the URL is wrong or AIdome is older
than the Telemetry API.

## Some metrics are missing

- A metric with no activity yet has no series.
- Check `metrics.allow` in the configuration file.
- The log says once when two targets read the same organization, or when a
  metric cannot be published.

## Counters dropped

Prometheus treats a drop as a counter reset, and `increase()` handles it.
Restarting the exporter does not reset the totals: they come from AIdome.
