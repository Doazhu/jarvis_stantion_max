#!/system/bin/sh
set -eu
umask 077
B=$(cd "$(dirname "$0")" && pwd -P)
case "$B" in /data/local/jc-agent.??????) ;;*)exit 30;;esac
cd "$B"
[ "$(stat -c '%u:%g:%a' "$B")" = 0:0:700 ]
sha256sum -c SHA256SUMS >/dev/null
D=/data/local/jarvis-control.CHANGEME
case "$D" in /data/local/jarvis-control.????????) ;;*)exit 31;;esac
[ ! -L "$D" ]
if [ $# = 1 ] && [ "$1" = --check ];then echo agent_rollback=ok;exit 0;fi
[ $# = 0 ]
[ -d "$D" ] || { echo agent=absent;exit 0; }
[ "$(stat -c '%u:%g:%a' "$D")" = 0:0:700 ]
if [ -f "$D/instance.pid" ];then
 read -r p start <"$D/instance.pid"
 case "$p" in ''|*[!0-9]*) exit 32;;esac
 if [ "$p" -gt 1 ] && [ -e "/proc/$p/stat" ] && [ "$(cut -d' ' -f22 "/proc/$p/stat")" = "$start" ];then
   [ "$(readlink "/proc/$p/exe")" = "$D/jarvis-control" ] || exit 33
   kill -TERM "$p"
   i=0
   while [ -e "/proc/$p/stat" ] && [ "$i" -lt 60 ];do sleep .1; i=$((i+1));done
   [ ! -e "/proc/$p/stat" ] || exit 34
 fi
fi
for p in $(pidof jarvis-control 2>/dev/null || :);do
 if [ "$(readlink "/proc/$p/exe" || :)" = "$D/jarvis-control" ];then echo process_still_live;exit 35;fi
done
if [ -d "$D/backups" ];then
 [ ! -L "$D/backups" ] && [ ! -e "$B/snapshots" ] || exit 36
 mv "$D/backups" "$B/snapshots"
fi
for x in jarvis-control VoiceCheck.jar public.pem peer.pem identity instance.lock instance.pid service.log;do
 [ ! -L "$D/$x" ] || exit 37
 if [ -f "$D/$x" ];then rm "$D/$x";fi
done
rmdir "$D"
echo agent=removed

