# aidome-exporter

A Prometheus exporter for AIdome. It reads an organization's running totals
(policy actions, DLP detections, blocked requests, LLM calls, tokens, cost and
notification deliveries) from the AIdome Telemetry API (contract v1) with a
read-only organization key, and serves them on `/metrics`.

> **Status:** under development. There is no release yet.

## License

[Apache-2.0](LICENSE)
