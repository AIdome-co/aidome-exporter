#!/usr/bin/env bash
# Install one form of the files in dist/ and check that it serves metrics from a
# stand-in AIdome. Run `make snapshot` first. Linux only.
#
# Usage: run.sh binary|deb|rpm|compose|offline
#
# The deb test installs a system package and uses sudo, so run it on a
# disposable machine.
set -euo pipefail

mode=${1:?usage: run.sh binary|deb|rpm|compose|offline}
root=$(cd "$(dirname "$0")/../.." && pwd)
dist=$root/dist
arch=$(uname -m | sed 's/x86_64/amd64/; s/aarch64/arm64/')
work=$(mktemp -d)
api=http://127.0.0.1:18081
key=install-test-key
pids=()

cleanup() {
  for pid in "${pids[@]}"; do kill "$pid" 2>/dev/null || true; done
  if [[ -f $work/stack/compose.yaml ]]; then
    (cd "$work/stack" && docker compose down --remove-orphans >/dev/null 2>&1) || true
  fi
  rm -rf "$work"
}
trap cleanup EXIT

python3 "$root/test/install/fake_aidome.py" 18081 &
pids+=($!)
# The exporter reads as soon as it starts and backs off after a failure, so the
# stand-in has to be listening first. Without a key it answers 401.
curl -s --noproxy '*' --retry 30 --retry-delay 1 --retry-connrefused -o /dev/null "$api"

# Succeeds once the exporter has read the stand-in AIdome.
check() {
  for _ in $(seq 30); do
    metrics=$(curl -fsS --noproxy '*' http://127.0.0.1:9877/metrics 2>/dev/null || true)
    if grep -q '^aidome_exporter_up{target="default"} 1' <<<"$metrics"; then
      echo "ok: $mode"
      return 0
    fi
    sleep 1
  done
  echo "FAILED: $mode did not serve values" >&2
  return 1
}

# Start the Compose stack in $work/stack. Host networking lets the container
# reach the stand-in AIdome on loopback.
stack_up() {
  local version=$1
  cd "$work/stack"
  cp .env.example .env
  sed -i "s/^AIDOME_EXPORTER_VERSION=.*/AIDOME_EXPORTER_VERSION=$version/; s|^AIDOME_URL=.*|AIDOME_URL=$api|" .env
  mkdir -m 700 secrets
  printf '%s' "$key" >secrets/aidome_key
  chmod 444 secrets/aidome_key
  printf 'services:\n  aidome-exporter:\n    network_mode: host\n    ports: !reset []\n' >compose.override.yaml
  docker compose up -d --pull never
  check
  for _ in $(seq 60); do
    status=$(docker inspect -f '{{.State.Health.Status}}' "$(docker compose ps -q)")
    [[ $status == healthy ]] && break
    sleep 1
  done
  [[ $status == healthy ]] || { echo "FAILED: container is $status" >&2; return 1; }
}

snapshot_image() {
  docker image ls --format '{{.Repository}}:{{.Tag}}' |
    grep -E "^ghcr.io/aidome-co/aidome-exporter:.*-snapshot-$arch$" | head -1
}

case $mode in
binary)
  tar -C "$work" -xzf "$dist"/aidome-exporter_*_linux_"$arch".tar.gz
  AIDOME_URL=$api AIDOME_KEY=$key "$work/aidome-exporter" &
  pids+=($!)
  check
  "$work/aidome-exporter" healthcheck
  ;;
deb)
  sudo dpkg -i "$dist"/aidome-exporter_*_linux_"$arch".deb
  sudo sed -i "s|^AIDOME_URL=.*|AIDOME_URL=$api|" /etc/aidome-exporter/aidome-exporter.env
  printf '%s' "$key" | sudo install -m 0600 /dev/stdin /etc/aidome-exporter/key
  sudo systemctl enable --now aidome-exporter
  check || { sudo journalctl -u aidome-exporter --no-pager | tail -30; exit 1; }
  sudo dpkg -r aidome-exporter
  if systemctl is-active --quiet aidome-exporter; then
    echo "FAILED: the service still runs after removal" >&2
    exit 1
  fi
  echo "ok: deb removed"
  ;;
rpm)
  docker run --rm --network host -v "$dist:/dist:ro" -e AIDOME_URL=$api -e AIDOME_KEY=$key \
    rockylinux/rockylinux:9-minimal sh -ec '
      rpm -i /dist/aidome-exporter_*_linux_'"$arch"'.rpm
      aidome-exporter & pid=$!
      for i in $(seq 30); do
        curl -fsS http://127.0.0.1:9877/metrics | grep -q "^aidome_exporter_up.* 1" && break
        sleep 1
      done
      curl -fsS http://127.0.0.1:9877/metrics | grep -q "^aidome_exporter_up.* 1"
      kill $pid
      rpm -e aidome-exporter'
  echo "ok: rpm"
  ;;
compose)
  image=$(snapshot_image)
  version=${image##*:}
  docker tag "$image" "ghcr.io/aidome-co/aidome-exporter:$version"
  mkdir "$work/stack"
  cp "$root/deploy/compose/compose.yaml" "$root/deploy/compose/.env.example" "$work/stack/"
  stack_up "$version"
  ;;
offline)
  image=$(snapshot_image)
  version=${image##*:}
  version=${version%-"$arch"}-offline
  OUT_DIR=$work "$root/scripts/offline-bundle.sh" "$version" "$arch" "$image"
  # Only the bundle may provide the image.
  docker image rm "ghcr.io/aidome-co/aidome-exporter:$version" "$image" >/dev/null
  (cd "$work" && sha256sum -c ./*.sha256)
  mkdir "$work/stack"
  tar -C "$work/stack" --strip-components=1 -xzf "$work"/*_offline_linux_"$arch".tar.gz
  docker load --input "$work/stack/image.tar"
  stack_up "$version"
  ;;
*)
  echo "unknown mode: $mode" >&2
  exit 2
  ;;
esac
