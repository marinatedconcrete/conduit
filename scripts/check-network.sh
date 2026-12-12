#!/bin/bash
set -euo pipefail
wg=golang.zx2c4.com/wireguard
stack=gvisor.dev/gvisor
latest=$(go mod download -json "$wg@latest")
upstream=$(jq -r .GoMod <<< "$latest")
required=$(go mod edit -json "$upstream" | jq -er --arg name "$stack" '.Require[] | select(.Path == $name).Version')
for module in "$wg" "$stack"; do
    current=$(go mod edit -json | jq -er --arg name "$module" '.Require[] | select(.Path == $name).Version')
    candidate=$required
    if [[ $module == "$wg" ]]; then candidate=$(jq -r .Version <<< "$latest"); fi
    if [[ "$current" != "$candidate" ]]; then
        echo "$module: review $current against $candidate"
        changed=1
    fi
done
exit "${changed:-0}"
