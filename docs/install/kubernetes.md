# Kubernetes

## Helm

Create the Secret, then install the chart:

```bash
kubectl create namespace monitoring
kubectl -n monitoring create secret generic aidome-exporter-key \
  --from-file=key=./aidome_key

helm install aidome-exporter oci://ghcr.io/aidome-co/charts/aidome-exporter \
  --namespace monitoring \
  --set aidome.url=https://aidome.example.com \
  --set aidome.existingSecret=aidome-exporter-key
```

All settings are in [`values.yaml`](../../deploy/helm/aidome-exporter/values.yaml).

To pull the container image from Quay.io once the release is mirrored, add
`--set image.repository=quay.io/aidome/aidome-exporter` to the Helm command.
The chart itself is still hosted on GHCR.

With the Prometheus Operator, add `--set serviceMonitor.enabled=true` and, for
alerts, `--set prometheusRule.enabled=true`. Set `serviceMonitor.labels` to
match your Prometheus selector.

Run one replica only. The chart does not offer more.

### Several organizations

Put one entry per organization in the Secret, then:

```yaml
aidome:
  url: https://aidome.example.com
  existingSecret: aidome-exporter-keys
config:
  targets:
    - name: sales
      key_file: /etc/aidome-exporter/keys/sales
    - name: support
      key_file: /etc/aidome-exporter/keys/support
```

### Rotating a key

Update the Secret. Kubernetes updates the mounted file within a minute or two
and the next poll uses it.

## Argo CD

Edit [`application.yaml`](../../deploy/argocd/application.yaml), create the
namespace and Secret, then `kubectl apply -f application.yaml`. For the Quay.io
mirror, set `image.repository` under `spec.source.helm.valuesObject`.
