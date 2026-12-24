#!/system/bin/sh
# Manual start of the bridge with Piper. Template: not executed on the device yet.
# It never stops a running bridge and does nothing while port 8443 is busy.
set -eu
umask 077
D=${1:-/data/local/jarvis-bridge}
C=$D/config.test.json
[ "$(id -u)" = 0 ] || { echo 'root required'; exit 1; }
[ -x "$D/quasar-bridge" ] && [ -f "$C" ] && [ ! -L "$C" ] || { echo 'missing files'; exit 1; }
[ -s /data/local/jarvis-tts/puriso.token ] || { echo 'missing token'; exit 1; }
if pgrep -x quasar-bridge >/dev/null || grep -qi ':20FB [^ ]* 0A ' /proc/net/tcp /proc/net/tcp6; then echo 'bridge already running'; exit 3; fi
set -a
. /data/quasar-bridge/runtime.env
set +a
[ "${QUASAR_LLM_STREAM:-}" = 1 ] || { echo 'QUASAR_LLM_STREAM=1 required'; exit 1; }
"$D/quasar-bridge" -config "$C" -check-config >/dev/null || { echo 'invalid config'; exit 1; }
cd /data/quasar-bridge
setsid "$D/quasar-bridge" -config "$C" </dev/null >>"$D/bridge.log" 2>&1 &
i=0
while [ "$i" -lt 40 ]; do
  if grep -qi ':20FB [^ ]* 0A ' /proc/net/tcp /proc/net/tcp6; then echo "bridge pid=$(pgrep -x quasar-bridge)"; exit 0; fi
  i=$((i+1)); sleep .25
done
echo 'bridge did not listen; fallback: /odm/bin/start-quasar.sh'
exit 2
