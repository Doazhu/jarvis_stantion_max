#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
root=$(cd .. && pwd)
ip=${JARVIS_STATION_IP:?Укажите адрес Станции в JARVIS_STATION_IP}
router=${ROUTER_BIN:-"$root/router/build/jarvis-router"}
jar=${VOICECHECK_JAR:-"$root/control-ui/voicecheck/VoiceCheck.jar"}
out=${JARVIS_PANEL_OUT:-build/jarvis-control}
flags="-s -w -X main.stationIP=$ip"
sum() {
  local v
  [ -f "$2" ] || { echo "Нет файла: $2" >&2; exit 1; }
  v=$(shasum -a 256 "$2" | cut -d' ' -f1)
  flags="$flags -X main.$1=$v"
}
folder() {
  [[ $3 =~ ^/[A-Za-z0-9._/-]+$ && $3 != *..* && $3 != *//* ]] || { echo "$2: нужен абсолютный путь из латинских букв, цифр и знаков . _ - /, без .." >&2; exit 1; }
  flags="$flags -X main.$1=${3%/}"
}
sum approvedRouter "$router"
sum packagedPlayer "$jar"
sum reloadPyHash "$root/tts-piper/piper-reload.py"
[ -z "${ROUTER_BIN_PREVIOUS:-}" ] || sum previousRouter "$ROUTER_BIN_PREVIOUS"
[ -z "${BRIDGE_BIN:-}" ] || sum qbHash "$BRIDGE_BIN"
[ -z "${BRIDGE_BIN_PREVIOUS:-}" ] || sum previousBridge "$BRIDGE_BIN_PREVIOUS"
[ -z "${JARVIS_BRIDGE_DIR:-}" ] || folder qbDir JARVIS_BRIDGE_DIR "$JARVIS_BRIDGE_DIR"
[ -z "${JARVIS_PIPER_DIR:-}" ] || folder piperDir JARVIS_PIPER_DIR "$JARVIS_PIPER_DIR"
if [ -n "${JARVIS_BLEND_COMMAND:-}" ]; then flags="$flags -X 'main.blendCommand=$JARVIS_BLEND_COMMAND'"; fi
mkdir -p "$(dirname "$out")"
out=$(cd "$(dirname "$out")" && pwd)/$(basename "$out")
cd src
GOOS=linux GOARCH=arm64 GOARM64=v8.0 GOEXPERIMENT=jsonv2 CGO_ENABLED=0 GOFLAGS= \
  go build -buildvcs=false -trimpath -ldflags "$flags" -o "$out" .
shasum -a 256 "$out"
