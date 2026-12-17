#!/bin/bash
set -eu
# renovate: datasource=npm depName=renovate
RENOVATE_VERSION=43.288.0
# renovate: datasource=npm depName=prettier
PRETTIER_VERSION=3.10.3
npm install --global --no-audit --no-fund "renovate@$RENOVATE_VERSION" "prettier@$PRETTIER_VERSION"
