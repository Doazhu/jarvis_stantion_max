#!/system/bin/sh
# Usage: service.sh stop <binary> | service.sh start <dir> <binary> [args...] | service.sh status <binary>
set -eu
umask 077

PROC=${JARVIS_PROC:-/proc}

die() { echo "service: $1" >&2; exit "${2:-1}"; }

check_path() {
  case $1 in
    /*) ;;
    *) die "not an absolute path: $1" 64 ;;
  esac
  case $1 in *..*|*[[:space:]]*) die "bad path: $1" 64 ;; esac
}

exe_link() {
  readlink "$PROC/$1/exe" 2>/dev/null || :
}

pids_for() {
  pf_bin=$1
  pf_out=
  for pf_d in "$PROC"/[0-9]*; do
    [ -d "$pf_d" ] || continue
    case ${pf_d##*/} in *[!0-9]*) continue ;; esac
    pf_link=$(exe_link "${pf_d##*/}")
    [ -n "$pf_link" ] || continue
    if [ "$pf_link" = "$pf_bin" ] || [ "$pf_link" = "$pf_bin (deleted)" ]; then
      pf_out="$pf_out ${pf_d##*/}"
    fi
  done
  printf '%s' "$pf_out"
}

pid_age() {
  pa_st=$(sed 's/.*) //' "$PROC/$1/stat" 2>/dev/null | cut -d ' ' -f20)
  pa_up=$(cut -d ' ' -f1 "$PROC/uptime" 2>/dev/null)
  case $pa_st in ''|*[!0-9]*) return 1 ;; esac
  case $pa_up in ''|*[!0-9.]*) return 1 ;; esac
  pa_up=${pa_up%.*}
  case $pa_up in '') pa_up=0 ;; esac
  echo $((pa_up - pa_st / 100))
}

cmd_status() {
  check_path "$1"
  st_pids=$(pids_for "$1")
  if [ -z "$st_pids" ]; then
    echo 'not running'
    return 0
  fi
  for st_p in $st_pids; do
    st_age=$(pid_age "$st_p" 2>/dev/null || :)
    if [ -n "$st_age" ]; then
      echo "pid=$st_p age=${st_age}s"
    else
      echo "pid=$st_p"
    fi
  done
  return 0
}

cmd_stop() {
  check_path "$1"
  sp_pids=$(pids_for "$1")
  if [ -z "$sp_pids" ]; then
    echo 'not running'
    return 0
  fi
  for sp_p in $sp_pids; do
    kill -TERM "$sp_p" 2>/dev/null || :
  done
  sp_i=0
  while [ "$sp_i" -lt 100 ]; do
    sp_alive=
    for sp_p in $sp_pids; do
      if kill -0 "$sp_p" 2>/dev/null; then sp_alive="$sp_alive $sp_p"; fi
    done
    if [ -z "$sp_alive" ]; then
      for sp_p in $sp_pids; do echo "stopped pid=$sp_p"; done
      return 0
    fi
    sp_i=$((sp_i + 1))
    sleep .1
  done
  die "did not stop:$sp_alive"
}

cmd_start() {
  sr_dir=$1
  sr_bin=$2
  shift 2
  check_path "$sr_dir"
  check_path "$sr_bin"
  [ -d "$sr_dir" ] || die "not a directory: $sr_dir" 64
  [ -x "$sr_bin" ] || die "not executable: $sr_bin" 64
  sr_pids=$(pids_for "$sr_bin")
  [ -z "$sr_pids" ] || die "already running:$sr_pids" 3
  sr_log=$sr_dir/service.log
  rm -f "$sr_log"
  setsid "$sr_bin" "$@" </dev/null >"$sr_log" 2>&1 &
  sleep 2
  sr_pids=$(pids_for "$sr_bin")
  [ -n "$sr_pids" ] || die 'process died at startup'
  echo "started pid=${sr_pids# }"
  return 0
}

cmd=${1:-}
[ -n "$cmd" ] || die 'usage: service.sh stop <binary> | service.sh start <dir> <binary> [args...] | service.sh status <binary>' 64
shift
case $cmd in
  stop) [ $# -eq 1 ] || die 'stop needs <binary>' 64; cmd_stop "$1" ;;
  start) [ $# -ge 2 ] || die 'start needs <dir> <binary>' 64; cmd_start "$@" ;;
  status) [ $# -eq 1 ] || die 'status needs <binary>' 64; cmd_status "$1" ;;
  *) die 'usage: service.sh stop <binary> | service.sh start <dir> <binary> [args...] | service.sh status <binary>' 64 ;;
esac
