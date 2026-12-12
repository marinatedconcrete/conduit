#!/bin/bash
set -euo pipefail
tag=${1:?missing tag}
dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT
./scripts/manifest.sh "$tag" "$2" > "$dir/conduit.yaml"
assets=$(gh release view "$tag" --json assets --jq '.assets[].name')
if grep -qxF conduit.yaml <<< "$assets"; then
    gh release download "$tag" -p conduit.yaml -O "$dir/existing.yaml"
    cmp "$dir/existing.yaml" "$dir/conduit.yaml"
else
    gh release upload "$tag" "$dir/conduit.yaml"
fi
