#!/usr/bin/env bash
# Build the bundle for hosts without internet access: the container image, the
# Compose file and install notes.
#
# Usage: offline-bundle.sh VERSION ARCH [SOURCE_IMAGE]
set -euo pipefail

version=${1:?usage: offline-bundle.sh VERSION ARCH [SOURCE_IMAGE]}
arch=${2:?usage: offline-bundle.sh VERSION ARCH [SOURCE_IMAGE]}
image=${IMAGE_REPO:-ghcr.io/aidome-co/aidome-exporter}:$version
source_image=${3:-}

root=$(cd "$(dirname "$0")/.." && pwd)
out=${OUT_DIR:-$root/dist}
name=aidome-exporter_${version}_offline_linux_$arch
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
mkdir -p "$work/$name" "$out"

# A source image (a local snapshot build) is used as it is. Otherwise pull every
# time: the tag may be present for the other architecture only.
if [[ -n $source_image ]]; then
  docker tag "$source_image" "$image"
else
  docker pull --platform "linux/$arch" "$image"
fi
docker save --platform "linux/$arch" --output "$work/$name/image.tar" "$image"

cp "$root/deploy/compose/compose.yaml" "$root/LICENSE" "$root/NOTICE" "$work/$name/"
sed "s/^AIDOME_EXPORTER_VERSION=.*/AIDOME_EXPORTER_VERSION=$version/" \
  "$root/deploy/compose/.env.example" >"$work/$name/.env.example"
cat >"$work/$name/INSTALL.txt" <<NOTES
aidome-exporter $version, offline bundle for linux/$arch

1. docker load --input image.tar
2. cp .env.example .env, then set AIDOME_URL.
3. mkdir -m 700 secrets
   Put the organization key in secrets/aidome_key and chmod 444 it.
4. docker compose up -d
NOTES

tar -C "$work" -czf "$out/$name.tar.gz" "$name"
(cd "$out" && sha256sum "$name.tar.gz" >"$name.tar.gz.sha256")
echo "$out/$name.tar.gz"
