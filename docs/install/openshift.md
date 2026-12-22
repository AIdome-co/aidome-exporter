# OpenShift

> Not yet verified on a real OpenShift cluster.

The [Helm chart](kubernetes.md) sets no user or group ID and asks for no extra
privileges, so it is meant to run under the `restricted-v2` security context
constraint without changes.

```bash
oc new-project aidome-monitoring
oc create secret generic aidome-exporter-key --from-file=key=./aidome_key
helm install aidome-exporter oci://ghcr.io/aidome-co/charts/aidome-exporter \
  --set aidome.url=https://aidome.example.com \
  --set aidome.existingSecret=aidome-exporter-key \
  --set serviceMonitor.enabled=true
```

Scraping a `ServiceMonitor` needs monitoring for user-defined projects to be
enabled in the cluster.
