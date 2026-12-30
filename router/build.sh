#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
mkdir -p build
ldflags="-s -w -X jarvis-router/internal/options.edition=voice"
if [[ -n "${JARVIS_MEDIA_JAR:-}" ]]; then
  if [[ "$JARVIS_MEDIA_JAR" != /* ]] || [[ ! "$JARVIS_MEDIA_JAR" =~ ^/[A-Za-z0-9._/-]+$ ]] || [[ "$JARVIS_MEDIA_JAR" == *".."* ]]; then
    echo "invalid JARVIS_MEDIA_JAR" >&2
    exit 1
  fi
  ldflags="$ldflags -X jarvis-router/internal/tvctl.path=$JARVIS_MEDIA_JAR"
fi
if [[ -n "${JARVIS_BLEND_PLAYLIST_ID:-}" ]]; then
  if [[ ! "$JARVIS_BLEND_PLAYLIST_ID" =~ ^[a-zA-Z0-9]{22}$ ]]; then
    echo "invalid JARVIS_BLEND_PLAYLIST_ID" >&2
    exit 1
  fi
  ldflags="$ldflags -X main.blendPlaylistID=$JARVIS_BLEND_PLAYLIST_ID"
fi
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 GOFLAGS= go build -buildvcs=false -trimpath \
  -ldflags "$ldflags" -o build/jarvis-router .
shasum -a 256 build/jarvis-router
