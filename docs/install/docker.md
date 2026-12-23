# Docker

The image is `ghcr.io/aidome-co/aidome-exporter`, for amd64 and arm64. It has no
shell and runs as user 65532, which must be able to read the key file.

```bash
mkdir -m 700 secrets
printf '%s' "$AIDOME_KEY" > secrets/aidome_key
chmod 444 secrets/aidome_key

docker run -d --name aidome-exporter \
  --read-only --cap-drop ALL --security-opt no-new-privileges \
  -p 127.0.0.1:9877:9877 \
  -v "$PWD/secrets/aidome_key:/run/secrets/aidome_key:ro" \
  -e AIDOME_URL=https://aidome.example.com \
  -e AIDOME_KEY_FILE=/run/secrets/aidome_key \
  ghcr.io/aidome-co/aidome-exporter:VERSION
```

Replace `VERSION` with a release, without the leading `v`. `docker ps` shows the
container as `healthy` once the built-in health check passes.

Once the release has been mirrored to Quay.io, you can use
`quay.io/aidome/aidome-exporter:VERSION` instead of the GHCR image.
