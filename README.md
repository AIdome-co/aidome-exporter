# aidome-exporter

A Prometheus exporter for AIdome. It reads an organization's running totals
(policy actions, DLP detections, blocked requests, LLM calls, tokens, cost and
notification deliveries) from the AIdome Telemetry API (contract v1) with a
read-only key, and serves them on `/metrics`.

> **Status:** pre-release. Install instructions apply from the first release.

```text
AIdome  <──  HTTPS, read-only key  ──  aidome-exporter  <──  scrape  ──  Prometheus
```

The exporter reads AIdome every 60 seconds in the background. A scrape is served
from memory and never calls AIdome.

## Quick start

1. In AIdome, open **Settings → Telemetry API** and create a key. Only an
   organization admin can. Copy it: it is shown once.
2. Run the exporter:

   ```bash
   export AIDOME_URL=https://aidome.example.com
   export AIDOME_KEY=...   # the key from step 1
   ./aidome-exporter
   ```

3. Check it: `curl -s http://127.0.0.1:9877/metrics | grep aidome_exporter_up`.
   `1` means it has current data.

## Install

| Where | Guide | Tested by CI |
| --- | --- | --- |
| Linux (binary, deb, rpm, systemd) | [linux](docs/install/linux.md) | yes |
| Docker | [docker](docs/install/docker.md) | yes |
| Docker Compose | [compose](docs/install/compose.md) | yes |
| Kubernetes (Helm, Argo CD) | [kubernetes](docs/install/kubernetes.md) | Helm on kind; Argo CD not yet verified |
| OpenShift | [openshift](docs/install/openshift.md) | not yet verified |
| EKS, GKE, AKS | [cloud Kubernetes](docs/install/cloud-kubernetes.md) | not yet verified |
| AWS ECS | [ecs](docs/install/ecs.md) | Terraform plan only; not yet verified on AWS |
| Without internet access | [air-gapped](docs/install/air-gapped.md) | yes, the Docker bundle |

## Documentation

- [Configuration](docs/configuration.md)
- [Metrics](docs/metrics.md)
- [Security](docs/security.md)
- [Troubleshooting](docs/troubleshooting.md)
- [Examples](examples/): configuration file, Prometheus, alerts, Grafana
- [Contributing](CONTRIBUTING.md)

## License

[Apache-2.0](LICENSE)

Free APT and YUM package hosting is provided by [Cloudsmith](https://cloudsmith.com).
