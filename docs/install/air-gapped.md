# Without internet access

On a machine with access, download from the
[releases page](https://github.com/AIdome-co/aidome-exporter/releases) and copy
to the target. Verify downloads first, see [Security](../security.md).

## Docker or Compose

```bash
sha256sum -c aidome-exporter_*_offline_linux_amd64.tar.gz.sha256
tar -xzf aidome-exporter_*_offline_linux_amd64.tar.gz
cd aidome-exporter_*_offline_linux_amd64
docker load --input image.tar
```

Then follow `INSTALL.txt` in the bundle.

## Linux packages or binary

The `deb`, `rpm` and `tar.gz` files have no dependencies to download. Follow
[Linux](linux.md).

## Kubernetes

Take the offline bundle and the chart file `aidome-exporter-VERSION.tgz`. Load
the image, push it to your registry, then install the chart from the file:

```bash
docker load --input image.tar
docker tag ghcr.io/aidome-co/aidome-exporter:VERSION registry.internal/aidome-exporter:VERSION
docker push registry.internal/aidome-exporter:VERSION

helm install aidome-exporter ./aidome-exporter-VERSION.tgz \
  --set image.repository=registry.internal/aidome-exporter \
  --set aidome.url=https://aidome.internal \
  --set aidome.existingSecret=aidome-exporter-key
```

A bundle holds one architecture. Use the one that matches your nodes.
