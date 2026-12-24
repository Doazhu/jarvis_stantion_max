#!/usr/bin/env bash
# Needs Go 1.27.4, JDK 17, Android SDK (ANDROID_HOME, platform 36, build-tools 36.0.0) and JARVIS_STATION_IP.
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
: "${ANDROID_HOME:?}" "${JARVIS_STATION_IP:?}"
[ -x "$root/bridge/build/quasar-bridge" ] || "$root/bridge/build.sh"
"$root/router/media-helper/build.sh"
"$root/router/build.sh"
"$root/control-ui/voicecheck/build.sh"
"$root/control-ui/build.sh"
