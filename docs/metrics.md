# Metrics

## AIdome totals

Every series has an `organization` label. The values are running totals that
AIdome computes; the exporter passes them through unchanged.

| Metric | Labels | Meaning |
| --- | --- | --- |
| `aidome_policy_actions_total` | `policy_name`, `action`, `rule_type` | Policy enforcement actions. |
| `aidome_dlp_detections_total` | `policy_name`, `action` | Actions raised by a DLP rule. |
| `aidome_requests_blocked_total` | `outcome` | Requests stopped by a policy. |
| `aidome_llm_calls_total` | `provider`, `model`, `source` | Calls that reached a provider. |
| `aidome_llm_tokens_total` | `provider`, `model`, `direction` | Tokens, `input` or `output`. |
| `aidome_llm_cost_usd_total` | `provider`, `model` | Estimated cost in US dollars. |
| `aidome_integration_deliveries_total` | `channel_type`, `outcome` | Notification delivery attempts. |

All are counters. Use `increase()` or `rate()`:

```promql
# Estimated cost in the last day, by model
sum by (model) (increase(aidome_llm_cost_usd_total[1d]))

# Blocked requests per hour
sum by (organization) (increase(aidome_requests_blocked_total[1h]))
```

The cost is AIdome's estimate, not the provider's invoice.

A metric added by a newer AIdome within contract v1 is published without
upgrading the exporter.

## Exporter health

| Metric | Labels | Meaning |
| --- | --- | --- |
| `aidome_exporter_up` | `target` | 1 while there are current values. |
| `aidome_exporter_polls_total` | `target` | Reads, successful or not. |
| `aidome_exporter_scrape_errors_total` | `target`, `reason` | Failed reads. |
| `aidome_exporter_skipped_series` | `target` | Series AIdome sent that cannot be published. Normally 0. |
| `aidome_exporter_poll_duration_seconds` | `target` | Duration of the last read. |
| `aidome_exporter_cache_age_seconds` | `target` | Time since the last successful read. |
| `aidome_exporter_token_expiry_timestamp_seconds` | `target` | When the key expires. |
| `aidome_exporter_rollup_updated_timestamp_seconds` | `target` | When AIdome last counted. |
| `aidome_exporter_target_info` | `target`, `organization` | Which organization a target reads. |
| `aidome_exporter_build_info` | `version`, `revision`, `goversion`, `contract_version` | The build. |

`reason` is `auth`, `rate_limited`, `http`, `network`, `invalid_response` or
`key`. The usual Go, process and `promhttp_metric_handler_*` metrics are
published too.

```promql
# Share of reads that failed in the last hour
sum by (target) (increase(aidome_exporter_scrape_errors_total[1h]))
  / sum by (target) (increase(aidome_exporter_polls_total[1h]))
```

## When AIdome cannot be read

| Situation | `up` | AIdome metrics |
| --- | --- | --- |
| Reads succeed | 1 | current |
| Outage, within the staleness limit | 1 | the last values |
| Outage, past the staleness limit | 0 | not published |
| Key refused | 0 | not published, at once |

After repeated failures the exporter waits longer between reads, up to five
minutes. It waits longer when
AIdome asks for it with `Retry-After`, up to one hour.
