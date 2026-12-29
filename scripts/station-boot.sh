#!/system/bin/sh
# Cold start on the station: router, agent, then the Piper bridge last. Idempotent, safe to
# re-run. Nothing is installed by this script, /odm is never written.
# Usage: station-boot.sh [router_bin] [router_config] [agent_dir] [bridge_dir] [bridge_script] [stock_launcher]
set -eu
umask 077

R=${1:-/data/jarvis/jarvis-router}
RC=${2:-/data/jarvis/router.json}
A=${3:-/data/local/jarvis-control}
BD=${4:-/data/local/jarvis-bridge}
SB=${5:-$(dirname "$0")/start-bridge.sh}
STOCK=${6:-/odm/bin/start-quasar.sh}
L=/data/jarvis/station-boot.lock

[ "$(id -u)" = 0 ] || { echo 'root required'; exit 1; }

lock() {
  if mkdir "$L" 2>/dev/null; then
    printf '%s\n' $$ >"$L/pid"
    return 0
  fi
  p=$(cat "$L/pid" 2>/dev/null || :)
  if [ -n "$p" ] && [ "$p" != "$$" ] && [ -d "/proc/$p" ]; then
    echo 'another boot in progress'
    return 1
  fi
  rm -rf "$L"
  mkdir "$L" 2>/dev/null || { echo 'cannot lock'; return 1; }
  printf '%s\n' $$ >"$L/pid"
}
lock || exit 4
trap 'rm -rf "$L"' EXIT INT TERM

router_pid() {
  for p in $(pgrep -x jarvis-router 2>/dev/null || :); do
    [ "$(readlink "/proc/$p/exe" 2>/dev/null)" = "$R" ] || continue
    printf '%s\n' "$p"
    return 0
  done
  return 1
}

router_health() {
  printf 'GET /healthz HTTP/1.0\r\n\r\n' | timeout 3 toybox nc -w 2 127.0.0.1 8090 2>/dev/null | grep -q ' 200 '
}

ROUTER=ok
if router_pid >/dev/null; then
  i=0
  while [ "$i" -lt 30 ]; do
    router_health && break
    i=$((i + 1)); sleep 1
  done
  router_health || ROUTER=fail
elif [ -x "$R" ] && [ -f "$RC" ] && [ ! -L "$RC" ] && [ -d /data/dropbear ]; then
  (cd /data/dropbear && exec setsid "$R" -config "$RC" </dev/null >>/data/jarvis/router.log 2>&1) &
  i=0
  while [ "$i" -lt 60 ]; do
    router_health && break
    i=$((i + 1)); sleep 1
  done
  router_health || ROUTER=fail
else
  ROUTER=missing
fi

AGENT=ok
agent_pid() {
  for p in $(pgrep -x jarvis-control 2>/dev/null || :); do
    case "$(readlink "/proc/$p/exe" 2>/dev/null)" in
      "$A"/jarvis-control) printf '%s\n' "$p"; return 0 ;;
    esac
  done
  return 1
}
if agent_pid >/dev/null; then
  :
elif [ -x "$A/jarvis-control" ] && [ -d "$A" ]; then
  (cd "$A" && exec setsid "$A/jarvis-control" serve </dev/null >>"$A/service.log" 2>&1) &
  i=0
  while [ "$i" -lt 10 ]; do
    agent_pid >/dev/null && break
    i=$((i + 1)); sleep 1
  done
  agent_pid >/dev/null || AGENT=fail
else
  AGENT=missing
fi

BRIDGE=stock
if [ "$ROUTER" = ok ] && [ -x "$SB" ]; then
  setsid "$SB" "$BD" "$STOCK" </dev/null >>"$BD/bridge-start.log" 2>&1 &
  BRIDGE=supervised
elif [ -x "$STOCK" ]; then
  "$STOCK" || :
fi

printf 'router=%s agent=%s bridge=%s\n' "$ROUTER" "$AGENT" "$BRIDGE"
