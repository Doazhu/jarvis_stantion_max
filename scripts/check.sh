#!/usr/bin/env bash
# Read-only health check. Prints process numbers and HTTP codes, never configs or logs.
set -euo pipefail
: "${JARVIS_STATION:?root@адрес Станции}" "${JARVIS_REDMI_ADB:?адрес:порт ADB}"
ssh -T -o BatchMode=yes -o StrictHostKeyChecking=yes -p 2222 "$JARVIS_STATION" /system/bin/sh <<'STATION'
code() { printf 'GET %s HTTP/1.1\r\nHost: 127.0.0.1\r\nConnection: close\r\n\r\n' "$2" | timeout 4 toybox nc -w 3 127.0.0.1 "$1" 2>/dev/null | head -1 | cut -d' ' -f2; }
for n in quasar-bridge jarvis-router jarvis-control librespot jarvis-watch.sh; do echo "station $n pid=$(pgrep -x "$n" | tr '\n' ' ')"; done
echo "station router http=$(code 8090 /healthz)"
echo "station piper http=$(code 18095 /healthz)"
stat -c 'station %a %n' /data/jarvis
STATION
adb -s "$JARVIS_REDMI_ADB" shell -T 'for u in 8123/ 18090/healthz 18095/healthz 18181/; do printf "redmi %s http=" "$u"; curl -s -o /dev/null -m 5 -w "%{http_code}\n" "http://127.0.0.1:$u"; done'
