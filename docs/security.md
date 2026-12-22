# Security

## The key

- A Telemetry API key can only read the totals of one organization.
- Keys expire. Alert on `aidome_exporter_token_expiry_timestamp_seconds`.
- Prefer a key file or your platform's secret store to an environment variable.
- To rotate: create the new key, replace the file, then revoke the old one. A
  key file is read on every poll. An environment variable, the systemd package
  and ECS need a restart.

The key is sent only in the `Authorization` header, never written to logs or
metrics. Redirects are not followed, so it is not handed to another host.

## Connection to AIdome

HTTPS is required. For a private certificate authority set
`--aidome.ca-file`. Certificate checks cannot be turned off.

## The /metrics endpoint

The metrics include policy names, models and cost. Keep the port inside your
monitoring network, or protect it with a
[web configuration file](https://github.com/prometheus/exporter-toolkit/blob/master/docs/web-configuration.md):

```yaml
tls_server_config:
  cert_file: server.crt
  key_file: server.key
basic_auth_users:
  # A bcrypt hash, for example from: htpasswd -nBC 12 ""
  prometheus: "$2y$12$..."
```

The package and Compose defaults differ: the systemd service listens on every
interface, Compose only on localhost.

## Verifying a release

Releases made while the repository is public are signed with
[cosign](https://docs.sigstore.dev):

```bash
cosign verify-blob checksums.txt \
  --bundle checksums.txt.sigstore.json \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  --certificate-identity-regexp '^https://github.com/AIdome-co/aidome-exporter/'
sha256sum --ignore-missing -c checksums.txt
```

The offline bundles have their own `.sha256` files.

To report a vulnerability, see [SECURITY.md](../SECURITY.md).
