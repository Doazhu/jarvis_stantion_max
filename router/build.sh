#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
mkdir -p build
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 GOFLAGS= go build -buildvcs=false -trimpath \
  -ldflags '-s -w -X jarvis-router/internal/options.edition=voice' -o build/jarvis-router .
shasum -a 256 build/jarvis-router
