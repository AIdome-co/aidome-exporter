#!/usr/bin/env bash
# Copy a released multi-arch image to another registry, keeping its digest.
#
#   mirror-image.sh SOURCE DESTINATION VERSION [--latest]
#
# SOURCE and DESTINATION are image names without a tag. A release that is not a
# pre-release also gets its MAJOR.MINOR tag, and --latest adds "latest".
# With SIGN=true the copy is signed with cosign.
set -euo pipefail

if [[ $# -lt 3 ]]; then
  echo "usage: $0 SOURCE DESTINATION VERSION [--latest]" >&2
  exit 2
fi
source=$1
destination=$2
version=$3

tags=(--tag "$destination:$version")
if [[ $version != *-* ]]; then
  tags+=(--tag "$destination:${version%.*}")
  if [[ ${4:-} == --latest ]]; then
    tags+=(--tag "$destination:latest")
  fi
fi

docker buildx imagetools create "${tags[@]}" "$source:$version"

if [[ ${SIGN:-false} == true ]]; then
  digest=$(docker buildx imagetools inspect "$destination:$version" --format '{{json .Manifest}}' | jq -r .digest)
  cosign sign --yes "$destination@$digest"
fi
