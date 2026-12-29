#!/system/bin/sh
# Usage: start-bridge.sh [--take-over] [--stop] [bridge_dir] [stock_launcher]
set -eu
umask 077

TAKEOVER=0
STOP=0
while [ $# -gt 0 ]; do
  case $1 in
    --take-over) TAKEOVER=1; shift ;;
    --stop) STOP=1; shift ;;
    --) shift; break ;;
    -*) echo 'usage: start-bridge.sh [--take-over] [--stop] [bridge_dir] [stock_launcher]' >&2; exit 64 ;;
    *) break ;;
  esac
done
EF_BRIDGE= EF_TTS= EF_QUASAR=
read_env_file() {
  ef=${JARVIS_BOOT_ENV:-/data/local/jarvis-boot.env}
  [ -f "$ef" ] || return 0
  [ ! -L "$ef" ] || { echo "env file is a symlink: $ef" >&2; return 1; }
  [ "$(stat -c %a "$ef")" = 600 ] || { echo "env file mode is not 600: $ef" >&2; return 1; }
  while IFS='=' read -r k v; do
    case $v in ''|..|*..*|*[[:space:]]*|*'"'*|*"'"*) continue ;; esac
    case $v in /*) ;; *) continue ;; esac
    case $k in
      JARVIS_BRIDGE_DIR) EF_BRIDGE=$v ;;
      JARVIS_TTS_DIR) EF_TTS=$v ;;
      JARVIS_QUASAR_DIR) EF_QUASAR=$v ;;
    esac
  done <"$ef"
  return 0
}
read_env_file || exit 1

D=${1:-${JARVIS_BRIDGE_DIR:-${EF_BRIDGE:-/data/local/jarvis-bridge}}}
STOCK=${2:-/odm/bin/start-quasar.sh}
STOCKBIN=${JARVIS_STOCK_BIN:-$(dirname "$STOCK")/quasar-bridge}
C=$D/config.test.json
T=${JARVIS_TTS_DIR:-${EF_TTS:-/data/local/jarvis-tts}}
Q=${JARVIS_QUASAR_DIR:-${EF_QUASAR:-/data/quasar-bridge}}
PROC=${JARVIS_PROC:-/proc}
NET=${JARVIS_NET:-$PROC/net}
BOOTID=${JARVIS_BOOT_ID:-$PROC/sys/kernel/random/boot_id}
ROUTER_PORT=${JARVIS_ROUTER_PORT:-8090}
PIPER_PORT=${JARVIS_PIPER_PORT:-18095}
L=$T/bridge-start.lock
LOG=$D/bridge-test.log

log() { printf '%s %s\n' "$(date +%s)" "$1" >>"$LOG"; }

listening() { grep -qi ':20FB [^ ]* 0A ' "$NET/tcp" "$NET/tcp6" 2>/dev/null; }
http_ok() { printf 'GET /healthz HTTP/1.0\r\n\r\n' | timeout 3 toybox nc -w 2 127.0.0.1 "$1" 2>/dev/null | grep -q ' 200 '; }
pids_of() { pgrep -x "$1" 2>/dev/null || :; }
exe_is() { [ "$(readlink "$PROC/$1/exe" 2>/dev/null)" = "$2" ]; }
boot_now() { cat "$BOOTID" 2>/dev/null || printf 'none'; }
mine_running() {
  for p in $(pids_of quasar-bridge); do
    if exe_is "$p" "$D/quasar-bridge"; then
      return 0
    fi
  done
  return 1
}
stock_running() {
  for p in $(pids_of quasar-bridge); do
    if exe_is "$p" "$STOCKBIN"; then
      return 0
    fi
  done
  return 1
}
lock_live() {
  p=$(cat "$L/pid" 2>/dev/null || :)
  case $p in ''|*[!0-9]*) return 1 ;; esac
  [ "$p" != "$$" ] || return 1
  [ -d "$PROC/$p" ] || return 1
  [ "$(cat "$L/boot" 2>/dev/null || :)" = "$(boot_now)" ] || return 1
  tr '\0' ' ' <"$PROC/$p/cmdline" 2>/dev/null | grep -q start-bridge || return 1
  return 0
}
take_lock() {
  if ! mkdir "$L" 2>/dev/null; then
    if lock_live; then echo 'another start in progress'; return 1; fi
    if [ ! -s "$L/pid" ]; then
      i=0
      while [ "$i" -lt 20 ]; do
        sleep .1
        if lock_live; then echo 'another start in progress'; return 1; fi
        [ -s "$L/pid" ] && break
        i=$((i + 1))
      done
    fi
    rm -rf "$L"
    mkdir "$L" 2>/dev/null || { echo 'cannot lock'; return 1; }
  fi
  printf '%s\n' $$ >"$L/pid"
  boot_now >"$L/boot"
}
stop_pids() {
  stop_pids_bin=$1
  for p in $(pids_of quasar-bridge); do
    exe_is "$p" "$stop_pids_bin" || continue
    kill -TERM "$p" 2>/dev/null || :
  done
  i=0
  while [ "$i" -lt 50 ]; do
    for p in $(pids_of quasar-bridge); do
      exe_is "$p" "$stop_pids_bin" || continue
      i=$((i + 1)); sleep .1; continue 2
    done
    return 0
  done
  for p in $(pids_of quasar-bridge); do
    exe_is "$p" "$stop_pids_bin" || continue
    kill -KILL "$p" 2>/dev/null || :
  done
}
stop_ours() { stop_pids "$D/quasar-bridge"; }
stop_stock() { stop_pids "$STOCKBIN"; }
launch() {
  (cd "$Q" && exec setsid "$D/quasar-bridge" -config "$C" </dev/null >>"$LOG" 2>&1) &
}
check_runtime_env() {
  re=$Q/runtime.env
  [ -f "$re" ] || { echo "runtime.env missing: $re"; return 1; }
  [ ! -L "$re" ] || { echo "runtime.env is a symlink: $re"; return 1; }
  [ "$(stat -c %u "$re")" = 0 ] || { echo "runtime.env owner is not root: $re"; return 1; }
  rem=$(stat -c %a "$re")
  case $rem in ''|*[!0-9]*) echo "runtime.env mode is not octal: $re"; return 1 ;; esac
  while [ "${#rem}" -lt 3 ]; do rem="0$rem"; done
  rem3=${rem#"${rem%???}"}
  case ${rem3#??} in 2|3|6|7) echo "runtime.env is world-writable: $re"; return 1 ;; esac
  gr=${rem3#?}
  gr=${gr%?}
  case $gr in 2|3|6|7) echo "runtime.env is group-writable: $re"; return 1 ;; esac
  return 0
}
warn_listen() {
  for bl in "$(dirname "$0")/bridge-listen.sh" "$(dirname "$0")/deploy/bridge-listen.sh"; do
    if [ -x "$bl" ]; then
      if ! bl_out=$(sh "$bl" check "$C" 2>/dev/null); then
        echo "warning: bridge listen is not closed: $bl_out" >&2
      fi
      return 0
    fi
  done
}
wait_listen() {
  i=0
  while [ "$i" -lt "$1" ]; do
    listening && return 0
    i=$((i + 1)); sleep .25
  done
  return 1
}
stable() {
  i=0
  while [ "$i" -lt "$1" ]; do
    listening || return 1
    i=$((i + 1)); sleep 5
  done
  return 0
}

[ "$(id -u)" = 0 ] || { echo 'root required'; exit 1; }

if [ "$STOP" = 1 ]; then
  if [ -d "$L" ] && lock_live; then
    p=$(cat "$L/pid")
    kill -TERM "$p" 2>/dev/null || :
    i=0
    while [ -d "$PROC/$p" ] && [ "$i" -lt 50 ]; do
      i=$((i + 1)); sleep .1
    done
    [ -d "$PROC/$p" ] && kill -KILL "$p" 2>/dev/null || :
    echo 'stopped supervisor'
  fi
  if mine_running; then
    stop_ours
    echo 'stopped bridge'
  fi
  for p in $(pids_of quasar-bridge); do
    exe_is "$p" "$STOCKBIN" && continue
    [ -n "$(readlink "$PROC/$p/exe" 2>/dev/null)" ] || continue
    echo "another bridge is still running: pid=$p, pass its directory" >&2
    exit 3
  done
  exit 0
fi

[ -x "$D/quasar-bridge" ] && [ -f "$C" ] && [ ! -L "$C" ] || { echo 'missing files'; exit 1; }
[ -s "$T/puriso.token" ] || { echo 'missing token'; exit 1; }
[ -x "$STOCK" ] || { echo "stock launcher missing: $STOCK"; exit 1; }
take_lock || exit 4
trap 'rm -rf "$L"' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
trap 'exit 129' HUP
[ -f "$LOG" ] || : >"$LOG"
chmod 600 "$LOG" 2>/dev/null || :

if [ "$TAKEOVER" = 0 ]; then
  if pids_of quasar-bridge | grep -q . || listening; then
    echo 'bridge already running'
    exit 3
  fi
  check_runtime_env || { echo 'staying on stock bridge'; exit 1; }
  set -a
  . "$Q/runtime.env"
  set +a
  [ "${QUASAR_LLM_STREAM:-}" = 1 ] || { echo 'QUASAR_LLM_STREAM=1 required'; exit 1; }
  "$D/quasar-bridge" -config "$C" -check-config >/dev/null || { echo 'invalid config'; exit 1; }
else
  if mine_running && listening; then
    :
  else
    i=0
    while [ "$i" -lt 240 ]; do
      stock_running && break
      mine_running && break
      i=$((i + 1)); sleep 1
    done
    if ! stock_running && ! mine_running; then
      log 'stock bridge did not appear'
      echo 'stock bridge did not appear'
      exit 7
    fi
    if ! mine_running; then
      http_ok "$ROUTER_PORT" || { echo 'router not healthy, staying on stock bridge'; exit 8; }
      check_runtime_env || { echo 'runtime.env not safe, staying on stock bridge'; exit 8; }
      set -a
      . "$Q/runtime.env"
      set +a
      [ "${QUASAR_LLM_STREAM:-}" = 1 ] || { echo 'QUASAR_LLM_STREAM=1 required'; exit 8; }
      "$D/quasar-bridge" -config "$C" -check-config >/dev/null || { echo 'invalid config'; exit 8; }
      i=0
      ready=0
      while [ "$i" -lt 60 ]; do
        if http_ok "$PIPER_PORT"; then ready=1; break; fi
        i=$((i + 1)); sleep 1
      done
      [ "$ready" = 1 ] || { echo 'piper channel not ready, staying on stock bridge'; exit 8; }
      log 'taking over from stock bridge'
      stop_stock
    fi
  fi
fi

warn_listen
fails=0
while :; do
  ours=0
  foreign=0
  for p in $(pids_of quasar-bridge); do
    if exe_is "$p" "$D/quasar-bridge"; then ours=1; else foreign=1; fi
  done
  if [ "$foreign" = 1 ]; then
    if [ "$TAKEOVER" = 1 ]; then
      log 'stock bridge relaunched, stopping it'
      stop_stock
      continue
    fi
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
  launch
  if ! wait_listen 40; then
    fails=$((fails + 1))
    log "bridge did not listen, consecutive failures=$fails"
    stop_ours
  fi
done

log 'fallback to stock bridge'
"$STOCK" || log 'stock launcher returned an error'
i=0
while [ "$i" -lt 120 ]; do
  listening && break
  i=$((i + 1)); sleep 1
done
if listening; then
  log 'stock bridge listening'
  echo 'fallback: stock bridge started'
  exit 5
fi
echo 'fallback failed: start the stock launcher manually'
exit 6
