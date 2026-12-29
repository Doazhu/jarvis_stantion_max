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

pids_for() {
  pf_bin=$1
  ls -l "$PROC"/[0-9]*/exe 2>/dev/null | while IFS= read -r pf_l; do
    case $pf_l in
      *" $PROC/"*"/exe -> $pf_bin"|*" $PROC/"*"/exe -> $pf_bin (deleted)")
        pf_x=${pf_l##* $PROC/}
        pf_p=${pf_x%%/*}
        pf_st=$(sed 's/.*) //' "$PROC/$pf_p/stat" 2>/dev/null | cut -d ' ' -f20)
        case $pf_st in ''|*[!0-9]*) pf_st=0 ;; esac
        echo "$pf_p:$pf_st"
        ;;
    esac
  done
}

proc_age() {
  pa_st=$1
  pa_up=$(cut -d ' ' -f1 "$PROC/uptime" 2>/dev/null)
  case $pa_up in ''|*[!0-9.]*) return 1 ;; esac
  pa_up=${pa_up%.*}
  case $pa_up in '') pa_up=0 ;; esac
  echo $((pa_up - pa_st / 100))
}

proc_same() {
  ps_p=$1
  ps_st=$2
  ps_bin=$3
  ps_link=$(readlink "$PROC/$ps_p/exe" 2>/dev/null || :)
  [ "$ps_link" = "$ps_bin" ] || [ "$ps_link" = "$ps_bin (deleted)" ] || return 1
  [ "$ps_st" = 0 ] && return 0
  ps_cur=$(sed 's/.*) //' "$PROC/$ps_p/stat" 2>/dev/null | cut -d ' ' -f20)
  [ "$ps_cur" = "$ps_st" ]
}

cmd_status() {
  check_path "$1"
  st_list=$(pids_for "$1")
  if [ -z "$st_list" ]; then
    echo 'not running'
    return 0
  fi
  for st_pair in $st_list; do
    st_p=${st_pair%%:*}
    st_st=${st_pair#*:}
    if [ "$st_st" -gt 0 ]; then
      st_age=$(proc_age "$st_st" 2>/dev/null || :)
      if [ -n "${st_age:-}" ]; then
        echo "pid=$st_p age=${st_age}s"
        continue
      fi
    fi
    echo "pid=$st_p"
  done
  return 0
}

cmd_stop() {
  check_path "$1"
  sp_bin=$1
  sp_list=$(pids_for "$sp_bin")
  if [ -z "$sp_list" ]; then
    echo 'not running'
    return 0
  fi
  for sp_pair in $sp_list; do
    kill -TERM "${sp_pair%%:*}" 2>/dev/null || :
  done
  sp_i=0
  while [ "$sp_i" -lt 100 ]; do
    sp_alive=
    for sp_pair in $sp_list; do
      sp_p=${sp_pair%%:*}
      sp_st=${sp_pair#*:}
      if proc_same "$sp_p" "$sp_st" "$sp_bin"; then sp_alive="$sp_alive $sp_p"; fi
    done
    if [ -z "$sp_alive" ]; then
      for sp_pair in $sp_list; do echo "stopped pid=${sp_pair%%:*}"; done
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
  sr_list=$(pids_for "$sr_bin")
  sr_pids=
  for sr_pair in $sr_list; do sr_pids="$sr_pids ${sr_pair%%:*}"; done
  [ -z "$sr_pids" ] || die "already running:$sr_pids" 3
  sr_log=$sr_dir/service.log
  rm -f "$sr_log"
  setsid "$sr_bin" "$@" </dev/null >"$sr_log" 2>&1 &
  sleep 2
  sr_list=$(pids_for "$sr_bin")
  [ -n "$sr_list" ] || die 'process died at startup'
  sr_pids=
  for sr_pair in $sr_list; do sr_pids="$sr_pids ${sr_pair%%:*}"; done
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
