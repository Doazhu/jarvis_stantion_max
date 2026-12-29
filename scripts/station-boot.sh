#!/system/bin/sh
# Usage: station-boot.sh [router_bin] [router_config] [agent_dir] [bridge_dir] [bridge_script] [stock_launcher]
set -eu
umask 077

DATA=${JARVIS_DATA_DIR:-/data/jarvis}
DROPBEAR=${JARVIS_DROPBEAR_DIR:-/data/dropbear}
PROC=${JARVIS_PROC:-/proc}
NET=${JARVIS_NET:-$PROC/net}
BOOTID=${JARVIS_BOOT_ID:-$PROC/sys/kernel/random/boot_id}
ROUTER_PORT=${JARVIS_ROUTER_PORT:-8090}

EF_BRIDGE= EF_AGENT= EF_TTS=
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
      JARVIS_AGENT_DIR) EF_AGENT=$v ;;
      JARVIS_TTS_DIR) EF_TTS=$v ;;
    esac
  done <"$ef"
  return 0
}
read_env_file || exit 1

TTS=${JARVIS_TTS_DIR:-${EF_TTS:-/data/local/jarvis-tts}}
R=${1:-$DATA/jarvis-router}
RC=${2:-$DATA/router.json}
A=${3:-${JARVIS_AGENT_DIR:-${EF_AGENT:-/data/local/jarvis-control}}}
BD=${4:-${JARVIS_BRIDGE_DIR:-${EF_BRIDGE:-/data/local/jarvis-bridge}}}
SB=${5:-$(dirname "$0")/start-bridge.sh}
STOCK=${6:-/odm/bin/start-quasar.sh}
STOCKBIN=${JARVIS_STOCK_BIN:-$(dirname "$STOCK")/quasar-bridge}
L=$DATA/station-boot.lock

[ "$(id -u)" = 0 ] || { echo 'root required'; exit 1; }

exe_is() { [ "$(readlink "$PROC/$1/exe" 2>/dev/null)" = "$2" ]; }
pids_of() { pgrep -x "$1" 2>/dev/null || :; }
boot_now() { cat "$BOOTID" 2>/dev/null || printf 'none'; }
listening() { grep -qi ':20FB [^ ]* 0A ' "$NET/tcp" "$NET/tcp6" 2>/dev/null; }
router_health() {
  printf 'GET /healthz HTTP/1.0\r\n\r\n' | timeout 3 toybox nc -w 2 127.0.0.1 "$ROUTER_PORT" 2>/dev/null | grep -q ' 200 '
}
lock_live() {
  p=$(cat "$L/pid" 2>/dev/null || :)
  case $p in ''|*[!0-9]*) return 1 ;; esac
  [ "$p" != "$$" ] || return 1
  [ -d "$PROC/$p" ] || return 1
  [ "$(cat "$L/boot" 2>/dev/null || :)" = "$(boot_now)" ] || return 1
  tr '\0' ' ' <"$PROC/$p/cmdline" 2>/dev/null | grep -q station-boot || return 1
  return 0
}
take_lock() {
  if ! mkdir "$L" 2>/dev/null; then
    if lock_live; then echo 'another boot in progress'; return 1; fi
    if [ ! -s "$L/pid" ]; then
      i=0
      while [ "$i" -lt 20 ]; do
        sleep .1
        if lock_live; then echo 'another boot in progress'; return 1; fi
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
take_lock || exit 4
trap 'rm -rf "$L"' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
trap 'exit 129' HUP

router_pid() {
  for p in $(pids_of jarvis-router); do
    exe_is "$p" "$R" || continue
    printf '%s\n' "$p"
    return 0
  done
  return 1
}

ROUTER=ok
if router_pid >/dev/null; then
  i=0
  while [ "$i" -lt 30 ]; do
    router_health && break
    i=$((i + 1)); sleep 1
  done
  router_health || ROUTER=fail
elif [ -x "$R" ] && [ -f "$RC" ] && [ ! -L "$RC" ] && [ -d "$DROPBEAR" ]; then
  (cd "$DROPBEAR" && exec setsid "$R" -config "$RC" </dev/null >>"$DATA/router.log" 2>&1) &
  i=0
  while [ "$i" -lt 60 ]; do
    router_health && break
    i=$((i + 1)); sleep 1
  done
  router_health || ROUTER=fail
else
  ROUTER=missing
fi

agent_pid() {
  for p in $(pids_of jarvis-control); do
    case "$(readlink "$PROC/$p/exe" 2>/dev/null)" in
      "$A"/jarvis-control) printf '%s\n' "$p"; return 0 ;;
    esac
  done
  return 1
}

AGENT=ok
if agent_pid >/dev/null; then
  :
elif [ -d "$A" ] && [ -x "$A/jarvis-control" ]; then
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

bridge_state() {
  for p in $(pids_of quasar-bridge); do
    e=$(readlink "$PROC/$p/exe" 2>/dev/null || :)
    if [ "$e" = "$BD/quasar-bridge" ]; then printf 'piper'; return 0; fi
    if [ "$e" = "$STOCKBIN" ]; then printf 'stock'; return 0; fi
  done
  printf 'none'
}
supervisor_alive() {
  SL=$TTS/bridge-start.lock
  [ -d "$SL" ] || return 1
  p=$(cat "$SL/pid" 2>/dev/null || :)
  case $p in ''|*[!0-9]*) return 1 ;; esac
  [ -d "$PROC/$p" ] || return 1
  [ "$(cat "$SL/boot" 2>/dev/null || :)" = "$(boot_now)" ] || return 1
  tr '\0' ' ' <"$PROC/$p/cmdline" 2>/dev/null | grep -q start-bridge || return 1
  return 0
}

BRIDGE=unknown
if [ "$ROUTER" = ok ] && [ -x "$SB" ]; then
  setsid "$SB" --take-over "$BD" "$STOCK" </dev/null >>"$BD/bridge-test.log" 2>&1 &
  saw_lock=0
  i=0
  while [ "$i" -lt 150 ]; do
    if [ -d "$TTS/bridge-start.lock" ]; then
      saw_lock=1
    fi
    case $(bridge_state) in
      piper) BRIDGE=piper; break ;;
      stock)
        if [ "$saw_lock" = 1 ]; then
          if supervisor_alive; then
            :
          else
            BRIDGE=stock; break
          fi
        elif [ "$i" -ge 60 ]; then
          BRIDGE=stock; break
        fi
        ;;
    esac
    i=$((i + 1)); sleep 1
  done
elif [ -x "$STOCK" ]; then
  "$STOCK" || :
  i=0
  while [ "$i" -lt 30 ]; do
    if [ "$(bridge_state)" = stock ]; then
      break
    fi
    i=$((i + 1)); sleep 1
  done
  BRIDGE=$(bridge_state)
fi

printf 'router=%s agent=%s bridge=%s\n' "$ROUTER" "$AGENT" "$BRIDGE"
