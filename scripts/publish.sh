#!/bin/bash
set -euo pipefail
ref=${1:?missing version reference}
candidate=$(docker image inspect --format '{{.Id}}' localhost/conduit:test)
if existing=$(docker manifest inspect "$ref" 2>&1); then
    test "$(jq -r .config.digest <<< "$existing")" = "$candidate" || {
        echo "The version already has a different image." >&2
        exit 1
    }
elif grep -Eqi 'manifest unknown|no such manifest|manifest_unknown' <<< "$existing"; then
    docker tag localhost/conduit:test "$ref"
    docker push "$ref"
else
    echo "$existing" >&2
    exit 1
fi
docker pull "$ref"
test "$(docker image inspect --format '{{.Id}}' "$ref")" = "$candidate"
docker image inspect --format '{{index .RepoDigests 0}}' "$ref" >> "${GITHUB_STEP_SUMMARY:-/dev/stdout}"
