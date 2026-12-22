# Configuration

## Flags

| Flag | Environment variable | Default | Meaning |
| --- | --- | --- | --- |
| `--aidome.url` | `AIDOME_URL` | | AIdome address. A path prefix is kept. |
| | `AIDOME_KEY` | | The key, when no key file is set. |
| `--aidome.key-file` | `AIDOME_KEY_FILE` | | File holding the key. Read on every poll. |
| `--config.file` | `AIDOME_CONFIG_FILE` | | Configuration file (below). |
| `--aidome.ca-file` | `AIDOME_CA_FILE` | | Extra certificate authority for AIdome. |
| `--aidome.allow-http` | | off | Send the key over plain HTTP. Test setups only. |
| `--poll.interval` | | `60s` | How often AIdome is read. At least `1s`. |
| `--poll.timeout` | | `10s` | Time limit for one read. |
| `--poll.staleness-limit` | | `5m` | How old values may be before they are dropped. |
| `--web.listen-address` | | `:9877` | Where `/metrics` is served. |
| `--health.listen-address` | | | Also serve the health checks here, without TLS or a password. |
| `--web.config.file` | | | TLS and password, see [Security](security.md). |
| `--log.level` | | `info` | `debug`, `info`, `warn` or `error`. |
| `--log.format` | | `logfmt` | `logfmt` or `json`. |

`HTTPS_PROXY`, `HTTP_PROXY` and `NO_PROXY` are honored when reading AIdome.

## Commands

- `aidome-exporter` (or `serve`) runs the exporter.
- `aidome-exporter healthcheck` exits 0 if a running exporter answers. Use
  `--url` when it does not listen on the default address.
- `aidome-exporter check-config` validates the settings, keys and CA file, then
  exits.

## Endpoints

| Path | Meaning |
| --- | --- |
| `/` | A page linking to the metrics. |
| `/metrics` | The metrics. |
| `/-/healthy` | The process is serving. |
| `/-/ready` | Every organization has been read at least once, or the read failed. |

With TLS or a password on, a health check cannot sign in. Pass
`--health.listen-address=127.0.0.1:9878` and point the check there. The Helm chart
does this for its readiness probe.

## Configuration file

Needed for several organizations or to publish only some metrics. It never holds
a key: each target names an environment variable or a file.

```yaml
aidome_url: https://aidome.example.com
targets:
  - name: sales
    key_env: AIDOME_KEY_SALES
  - name: support
    key_file: /etc/aidome-exporter/keys/support
    # A target may point at another AIdome.
    aidome_url: https://aidome-eu.example.com
metrics:
  # Leave out to publish everything.
  allow:
    - aidome_llm_cost_usd_total
    - aidome_requests_blocked_total
```

`--aidome.key-file` cannot be combined with a configuration file. When the file
lists targets, `AIDOME_KEY` is used only by a target that names it.

Each target needs a key from a different organization. Two keys of one
organization would publish the same series twice, so the second is skipped.
