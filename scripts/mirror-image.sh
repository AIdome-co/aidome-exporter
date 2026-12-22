#!/usr/bin/env bash
# Copy a released multi-arch image to another registry, keeping its digest.
#
#   mirror-image.sh SOURCE DESTINATION VERSION [--minor] [--latest]
#
# SOURCE and DESTINATION are image names without a tag. --minor also moves the
# MAJOR.MINOR tag and --latest moves "latest"; pass them only for the newest
# release they stand for.
# With SIGN=true the copy is signed with cosign.
set -euo pipefail

if [[ $# -lt 3 ]]; then
  echo "usage: $0 SOURCE DESTINATION VERSION [--minor] [--latest]" >&2
  exit 2
fi
source=$1
destination=$2
version=$3

tags=(--tag "$destination:$version")
for flag in "${@:4}"; do
  case $flag in
    --minor) tags+=(--tag "$destination:${version%.*}") ;;
    --latest) tags+=(--tag "$destination:latest") ;;
    *) echo "unknown option: $flag" >&2; exit 2 ;;
  esac
done

docker buildx imagetools create "${tags[@]}" "$source:$version"

if [[ ${SIGN:-false} == true ]]; then
  digest=$(docker buildx imagetools inspect "$destination:$version" --format '{{json .Manifest}}' | jq -r .digest)
  cosign sign --yes "$destination@$digest"
fi
