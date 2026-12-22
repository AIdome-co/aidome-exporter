#!/usr/bin/env bash
# Install the chart on a kind cluster, with the snapshot image and a stand-in
# AIdome in the cluster, and check that it serves metrics. Run `make snapshot`
# first. Needs kind, kubectl and helm, and the cluster already created.
set -euo pipefail

cd "$(dirname "$0")/../.."
cluster=${KIND_CLUSTER:-kind}
arch=$(uname -m | sed 's/x86_64/amd64/; s/aarch64/arm64/')
image=$(docker image ls --format '{{.Repository}}:{{.Tag}}' |
  grep -E "^ghcr.io/aidome-co/aidome-exporter:.*-snapshot-$arch$" | head -1)
kind load docker-image --name "$cluster" "$image"

kubectl create configmap stand-in --from-file=test/install/fake_aidome.py \
  --from-file=internal/testdata/v1.example.json
kubectl apply -f test/helm/stand-in.yaml
kubectl create secret generic aidome-key --from-literal=key=install-test-key

debug() {
  kubectl get pods -o wide
  kubectl describe pods -l app.kubernetes.io/name=aidome-exporter | tail -30
  kubectl logs -l app.kubernetes.io/name=aidome-exporter --tail=30
}
trap debug ERR

# The exporter backs off after a failed read, so the stand-in goes first.
kubectl rollout status deployment/stand-in --timeout=180s

helm install aidome-exporter deploy/helm/aidome-exporter \
  --set image.tag="${image##*:}" \
  --set aidome.url=http://stand-in:8080 --set aidome.allowHttp=true \
  --set aidome.existingSecret=aidome-key \
  --wait --timeout 180s

for _ in $(seq 30); do
  metrics=$(kubectl get --raw /api/v1/namespaces/default/services/aidome-exporter:metrics/proxy/metrics || true)
  if grep -q '^aidome_exporter_up{target="default"} 1' <<<"$metrics"; then
    echo "ok: chart"
    exit 0
  fi
  sleep 2
done
echo "FAILED: the chart did not serve values" >&2
debug
exit 1
