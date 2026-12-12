#!/bin/bash
set -euo pipefail
tag=${1:?expected vX.Y.Z}
digest=${2:?expected sha256 digest}
[[ $tag =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]]
[[ $digest =~ ^sha256:[0-9a-f]{64}$ ]]
sed -e "s/RELEASE_VERSION/$tag/g" -e "s/IMAGE_DIGEST/$digest/g" deploy/conduit.yaml.in
