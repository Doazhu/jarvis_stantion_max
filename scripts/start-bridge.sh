#!/system/bin/sh
# Supervised start of the bridge with Piper. After 3 consecutive failures falls back to the
# stock launcher. Never stops a running bridge, never writes to /odm.
# Usage: start-bridge.sh [bridge_dir] [stock_launcher]
set -eu
umask 077

D=${1:-/data/local/jarvis-bridge}
STOCK=${2:-/odm/bin/start-quasar.sh}
C=$D/config.test.json
T=/data/local/jarvis-tts
L=$T/bridge-start.lock
LOG=$D/bridge-start.log

[ "$(id -u)" = 0 ] || { echo 'root required'; exit 1; }
[ -x "$D/quasar-bridge" ] && [ -f "$C" ] && [ ! -L "$C" ] || { echo 'missing files'; exit 1; }
[ -s "$T/puriso.token" ] || { echo 'missing token'; exit 1; }
[ -x "$STOCK" ] || { echo "stock launcher missing: $STOCK"; exit 1; }

log() { printf '%s %s\n' "$(date +%s)" "$1" >>"$LOG"; }
listening() { grep -qi ':20FB [^ ]* 0A ' /proc/net/tcp /proc/net/tcp6; }

lock() {
  if mkdir "$L" 2>/dev/null; then
    printf '%s\n' $$ >"$L/pid"
    return 0
  fi
  p=$(cat "$L/pid" 2>/dev/null || :)
  if [ -n "$p" ] && [ "$p" != "$$" ] && [ -d "/proc/$p" ]; then
    echo 'another start in progress'
    return 1
  fi
  rm -rf "$L"
  mkdir "$L" 2>/dev/null || { echo 'cannot lock'; return 1; }
  printf '%s\n' $$ >"$L/pid"
}
lock || exit 4
trap 'rm -rf "$L"' EXIT INT TERM

if pgrep -x quasar-bridge >/dev/null || listening; then echo 'bridge already running'; exit 3; fi

set -a
. /data/quasar-bridge/runtime.env
set +a
[ "${QUASAR_LLM_STREAM:-}" = 1 ] || { echo 'QUASAR_LLM_STREAM=1 required'; exit 1; }
"$D/quasar-bridge" -config "$C" -check-config >/dev/null || { echo 'invalid config'; exit 1; }

wait_listen() {
  i=0
  while [ "$i" -lt "$1" ]; do
    listening && return 0
    i=$((i + 1)); sleep .25
  done
  return 1
}

stop_ours() {
  for p in $(pgrep -x quasar-bridge 2>/dev/null || :); do
    [ "$(readlink "/proc/$p/exe" 2>/dev/null)" = "$D/quasar-bridge" ] || continue
    kill -TERM "$p" 2>/dev/null || :
  done
  i=0
  while [ "$i" -lt 40 ]; do
    pgrep -x quasar-bridge >/dev/null || return 0
    i=$((i + 1)); sleep .1
  done
  for p in $(pgrep -x quasar-bridge 2>/dev/null || :); do
    [ "$(readlink "/proc/$p/exe" 2>/dev/null)" = "$D/quasar-bridge" ] || continue
    kill -KILL "$p" 2>/dev/null || :
  done
}

stable() {
  i=0
  while [ "$i" -lt "$1" ]; do
    listening || return 1
    i=$((i + 1)); sleep 5
  done
  return 0
}

fails=0
while :; do
  ours=0
  foreign=0
  for p in $(pgrep -x quasar-bridge 2>/dev/null || :); do
    if [ "$(readlink "/proc/$p/exe" 2>/dev/null)" = "$D/quasar-bridge" ]; then
      ours=1
    else
      foreign=1
    fi
  done
  if [ "$foreign" = 1 ]; then
    log 'foreign bridge running, exiting'
    echo 'bridge already running'
    exit 3
  fi
  if [ "$ours" = 1 ]; then
    if listening && stable 12; then
      fails=0
      continue
    fi
    fails=$((fails + 1))
    log "bridge died, consecutive failures=$fails"
    stop_ours
    continue
  fi
  [ "$fails" -lt 3 ] || break
  log "start attempt, consecutive failures=$fails"
  (cd /data/quasar-bridge && exec setsid "$D/quasar-bridge" -config "$C" </dev/null >>"$D/bridge.log" 2>&1) &
  if ! wait_listen 40; then
    fails=$((fails + 1))
    log "bridge did not listen, consecutive failures=$fails"
    stop_ours
  fi
done

log 'fallback to stock bridge'
"$STOCK" || log 'stock launcher returned an error'
if wait_listen 120; then
  log 'stock bridge listening'
  echo 'fallback: stock bridge started'
  exit 5
fi
echo 'fallback failed: start /odm/bin/start-quasar.sh manually'
exit 6
