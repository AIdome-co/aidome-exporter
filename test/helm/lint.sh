#!/usr/bin/env bash
# Render the chart in its main shapes and validate the result. Needs helm and
# kubeconform.
set -euo pipefail

cd "$(dirname "$0")/../.."
chart=deploy/helm/aidome-exporter
base=(--set aidome.url=https://aidome.example.com --set aidome.existingSecret=keys)
# shellcheck disable=SC2034 # read through the nameref below
all=(
  "${base[@]}"
  --set serviceMonitor.enabled=true --set prometheusRule.enabled=true
  --set networkPolicy.enabled=true --set webConfig.existingSecret=web --set webConfig.scheme=https
  --set aidome.caSecret.name=ca --set 'config.targets[0].name=a'
  --set 'config.targets[0].key_file=/etc/aidome-exporter/keys/a'
)

helm lint --strict "$chart" "${base[@]}"

for values in base all; do
  declare -n args=$values
  # The Prometheus Operator kinds have no schema here and are skipped.
  helm template x "$chart" --kube-version 1.31.0 "${args[@]}" | kubeconform -strict -summary -ignore-missing-schemas
done

# Each of these must be refused.
refused() {
  local why=$1
  shift
  if helm template x "$chart" --kube-version 1.31.0 "$@" >/dev/null 2>&1; then
    echo "FAILED: accepted $why" >&2
    exit 1
  fi
  echo "ok: refused $why"
}
refused "no key Secret" --set aidome.url=https://aidome.example.com
refused "no URL" --set aidome.existingSecret=keys
refused "a key as a value" "${base[@]}" --set aidome.key=secret

rendered=$(helm template x "$chart" --kube-version 1.31.0 "${base[@]}")
if grep -qE "runAsUser|runAsGroup|fsGroup" <<<"$rendered"; then
  echo "FAILED: a fixed ID would break OpenShift" >&2
  exit 1
fi
echo "ok: no fixed user or group ID"
