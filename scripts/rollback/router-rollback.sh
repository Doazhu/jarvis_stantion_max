#!/system/bin/sh
set -eu
umask 077
export PATH=/system/bin:/system/xbin:/vendor/bin:/sbin
B=$(cd "$(dirname "$0")" && pwd -P)
case "$B" in /data/local/jc-router.??????) ;; *) exit 30;;esac
cd "$B"
D=/data/jarvis
F=$D/jarvis-router
OLD=CHANGE_ME_OLD_SHA256
NEW=CHANGE_ME_NEW_SHA256
sum() { sha256sum "$1" | cut -c1-64; }
file() { [ -f "$1" ] && [ ! -L "$1" ] && [ "$(stat -c '%u:%g:%a:%h' "$1")" = "$2" ]; }
tick() { cut -d' ' -f22 "/proc/$1/stat"; }
router() { pidof jarvis-router 2>/dev/null || :; }
valid() {
  [ "$(id -u)" = 0 ] && [ "$(stat -c '%u:%g:%a' "$B")" = 0:0:700 ] || return 1
  [ ! -L "$D" ] && [ "$(stat -c '%u:%g:%a' "$D")" = 0:0:750 ] || return 1
  sha256sum -c SHA256SUMS >/dev/null || return 1
  file "$B/original" 0:0:600:1 && [ "$(sum "$B/original")" = "$OLD" ] || return 1
  file "$F" 0:0:755:1 && file "$D/router.json" 0:0:600:1 && file "$D/router.log" 0:0:600:1 || return 1
  case "$(sum "$F")" in "$NEW"|"$OLD") ;; *) return 1;; esac
  [ "$(stat -c '%d' "$B")" = "$(stat -c '%d' "$D")" ] || return 1
}
health() {
 printf 'GET /healthz HTTP/1.1\r\nHost: 127.0.0.1:8090\r\nConnection: close\r\n\r\n' | timeout 3 toybox nc -w 2 127.0.0.1 8090 2>/dev/null | grep -q '^HTTP/1.1 200 '
}
idle() { ! grep -hE '^[[:space:]]*[0-9]+:[[:space:]]+[0-9A-Fa-f]+:1F9A [^[:space:]]+ 01 ' /proc/net/tcp /proc/net/tcp6 >/dev/null; }
free_window() {
 w=$(pgrep -x jarvis-watch.sh 2>/dev/null || :)
 case "$w" in ''|*[!0-9]*) return 1;;esac
 i=0
 while [ "$i" -lt 36 ]; do
   for child in $(cat "/proc/$w/task/$w/children" 2>/dev/null || pgrep -P "$w" -x sleep || :); do
     [ "$(cat "/proc/$child/comm" 2>/dev/null)" = sleep ] || continue
     now=$(cut -d. -f1 /proc/uptime)
     started=$(tick "$child" 2>/dev/null || :)
     if [ -n "$started" ] && [ "$((now-started/100))" -lt 21 ];then return 0; fi
   done
   i=$((i+1));sleep 0.35
 done
 return 1
}
launch() {
 if ! pgrep -x jarvis-router >/dev/null 2>&1; then
   (cd /data/dropbear && exec setsid "$F" -config "$D/router.json" </dev/null >>"$D/router.log" 2>&1) &
 fi
 i=0
 while [ "$i" -lt 45 ];do
   rp=$(router)
   case "$rp" in ''|*[!0-9]*) ;; *)
     if [ "$(readlink /proc/"$rp"/exe)" = "$F" ] && health; then
       [ "$(sum /proc/"$rp"/exe)" = "$1" ] || return 1
       if [ "$1" = "$NEW" ];then
         [ -S "$D/jarvis-control.sock" ] && [ "$(stat -c '%u:%g:%a' "$D/jarvis-control.sock")" = '0:0:600' ] || return 1
       fi
       printf 'router_pid=%s http=200 digest=%s\n' "$rp" "$1"
       return 0
     fi
   ;; esac
   i=$((i+1));sleep .15
 done
 return 1
}
swap_binary() {
 desired=$1
 src=$2
 [ "$(sum "$src")" = "$desired" ] || return 1
 p=$(router)
 case "$p" in *[!0-9]*) return 1;; esac
 if [ -n "$p" ];then
   [ "$p" -gt 1 ] && [ "$(cat /proc/"$p"/comm)" = jarvis-router ] || return 1
   was=$(sum "/proc/$p/exe")
   case "$was" in "$OLD"|"$NEW") ;; *) return 1;; esac
   stamp=$(tick "$p")
   if [ "$was" = "$desired" ] && [ "$(sum "$F")" = "$desired" ];then launch "$desired";return $?;fi
 fi
 tmp=$(mktemp "$D/.jc-router.XXXXXX") || return 1
 cp "$src" "$tmp" && chown 0:0 "$tmp" && chmod 755 "$tmp" && [ "$(sum "$tmp")" = "$desired" ] || { rm -f "$tmp";return 1; }
 if [ "$(router)" != "$p" ];then rm -f "$tmp"; return 1;fi
 mv -f "$tmp" "$F" || return 1
 if [ -n "$p" ] && [ "$was" != "$desired" ];then
   [ "$(tick "$p")" = "$stamp" ] && [ "$(sum "/proc/$p/exe")" = "$was" ] || return 1
   kill -TERM "$p" || return 1
   i=0
   while [ -d "/proc/$p" ] && [ "$i" -lt 32 ];do sleep .075;i=$((i+1));done
   [ ! -d "/proc/$p" ] || return 1
 fi
 if [ "$desired" = "$OLD" ] && [ -S "$D/jarvis-control.sock" ] && [ "$(stat -c '%u:%g:%a' "$D/jarvis-control.sock")" = 0:0:600 ];then rm "$D/jarvis-control.sock";fi
 launch "$desired"
}
valid || exit 32
case "$#" in 0) op=rollback;;1) op=$1;;*) exit 33;;esac
case "$op" in
 --check)
   printf 'rollback=checked original=%s\n' "$OLD"
 ;;
 --apply)
   file "$B/candidate" 0:0:700:1 && [ "$(sum candidate)" = "$NEW" ] || exit 35
   [ "$(sum "/proc/$(router)/exe")" = "$OLD" ] || exit 36
   [ ! -e "$D/jarvis-control.sock" ] && [ ! -L "$D/jarvis-control.sock" ] && health || exit 39
   free_window && idle || { echo busy_no_changes;exit 40; }
   if ! swap_binary "$NEW" "$B/candidate";then
     echo auto_recovery
     swap_binary "$OLD" "$B/original" || exit 42
     exit 41
   fi
   echo switched
 ;;
 rollback)
   free_window || { [ -z "$(router)" ] || exit 43; }
   swap_binary "$OLD" "$B/original" || exit 44
   echo restored
 ;;
 *) exit 34 ;;
esac

