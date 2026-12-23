# Docker Compose

Take [`compose.yaml` and `.env.example`](../../deploy/compose/) from the release
you want.

```bash
cp .env.example .env      # set AIDOME_EXPORTER_VERSION and AIDOME_URL
mkdir -m 700 secrets
printf '%s' "$AIDOME_KEY" > secrets/aidome_key
chmod 444 secrets/aidome_key
docker compose up -d
```

To use the Quay.io mirror once the release is available there, replace
`ghcr.io/aidome-co/aidome-exporter` with `quay.io/aidome/aidome-exporter` in
`compose.yaml`, keeping the version variable unchanged.

The port is bound to localhost. A Prometheus in the same Compose project can
scrape `aidome-exporter:9877` without publishing a port.
