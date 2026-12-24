#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
root=$(cd .. && pwd)
ip=${JARVIS_STATION_IP:?Укажите адрес Станции в JARVIS_STATION_IP}
router=${ROUTER_BIN:-"$root/router/build/jarvis-router"}
jar=${VOICECHECK_JAR:-"$root/control-ui/voicecheck/VoiceCheck.jar"}
sum() { shasum -a 256 "$1" | cut -d' ' -f1; }
mkdir -p build
flags="-s -w -X main.approvedRouter=$(sum "$router") -X main.packagedPlayer=$(sum "$jar")"
flags="$flags -X main.reloadPyHash=$(sum "$root/tts-piper/piper-reload.py") -X main.stationIP=$ip"
if [ -n "${JARVIS_BLEND_COMMAND:-}" ]; then flags="$flags -X 'main.blendCommand=$JARVIS_BLEND_COMMAND'"; fi
cd src
GOOS=linux GOARCH=arm64 GOARM64=v8.0 GOEXPERIMENT=jsonv2 CGO_ENABLED=0 GOFLAGS= \
  go build -buildvcs=false -trimpath -ldflags "$flags" -o ../build/jarvis-control .
shasum -a 256 ../build/jarvis-control
