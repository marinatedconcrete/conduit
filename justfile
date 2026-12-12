default:
    @just --list

format:
    gofmt -w cmd internal
    just --unstable --fmt
    prettier --write '*.md' '*.json' '.devcontainer/*.json' '.github/workflows/*.yml'

check-format:
    test -z "$(gofmt -l cmd internal)"
    just --unstable --fmt --check
    prettier --check '*.md' '*.json' '.devcontainer/*.json' '.github/workflows/*.yml'

lint: check-format
    just --summary >/dev/null
    go mod tidy -diff
    golangci-lint run
    actionlint
    shellcheck .devcontainer/build_files/*.sh scripts/*.sh
    hadolint --failure-threshold warning Containerfile .devcontainer/Containerfile
    droast Containerfile
    droast .devcontainer/Containerfile
    renovate-config-validator --strict --no-global renovate.json

test:
    go vet ./...
    go test -race -timeout 2m ./...

check: lint test check-manifest

build-image engine="docker":
    {{ engine }} build --platform linux/amd64 --build-arg SOURCE_DATE_EPOCH=0 -f Containerfile -t localhost/conduit:test .

smoke engine="docker":
    ./scripts/smoke.sh localhost/conduit:test {{ engine }}

check-network:
    ./scripts/check-network.sh

check-manifest:
    #!/bin/bash
    set -euo pipefail
    digest=$(printf 'sha256:%064d' 0)
    ./scripts/manifest.sh v1.2.3 "$digest" | kubeconform -strict -summary -exit-on-error
    kubeconform -strict -summary -exit-on-error deploy/peer.yaml

e2e tag="":
    ./scripts/e2e.sh "{{ tag }}"
