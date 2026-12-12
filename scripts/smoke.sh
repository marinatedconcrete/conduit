#!/bin/bash
set -euo pipefail
image=${1:-localhost/conduit:test}
engine=${2:-docker}
dir=$(mktemp -d)
id=
cleanup() {
    if [[ -n "$id" ]]; then "$engine" rm -f "$id" >/dev/null; fi
    rm -rf "$dir"
}
trap cleanup EXIT
head -c 32 /dev/urandom | base64 > "$dir/key"
chmod 0440 "$dir/key"
group=$(id -g)
if [[ $engine == podman ]]; then group=0; fi
id=$("$engine" run -d --read-only --cap-drop=ALL --security-opt=no-new-privileges \
    --group-add "$group" --mount "type=bind,src=$dir/key,dst=/key,readonly" \
    "$image" -local 192.0.2.1 -endpoint 198.51.100.1:51820 -target 192.0.2.2:443 \
    -peer-key "$(head -c 32 /dev/urandom | base64)" -private-key-file /key)
for _ in {1..30}; do
    if "$engine" logs "$id" 2>&1 | grep listening >/dev/null; then break; fi
    sleep 0.2
done
"$engine" logs "$id" 2>&1 | grep listening
"$engine" stop -t 25 "$id" >/dev/null
test "$("$engine" inspect -f '{{.State.ExitCode}}' "$id")" = 0
"$engine" logs "$id" 2>&1 | grep stopped
"$engine" cp "$id:/conduit" "$dir/binary"
readelf -l "$dir/binary" > "$dir/headers"
if grep -q INTERP "$dir/headers"; then exit 1; fi
if command -v go >/dev/null; then go version -m "$dir/binary"; fi
