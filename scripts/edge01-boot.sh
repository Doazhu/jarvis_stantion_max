#!/data/data/com.termux/files/usr/bin/sh
# Termux:Boot example for the aux server. Copy into ~/.termux/boot/<name> with mode 0700.
# Nothing starts before the first unlock after reboot: Android Direct Boot holds BOOT_COMPLETED
# until the PIN is entered. Template: not executed on the device yet.
set -eu
umask 077
export HOME=/data/data/com.termux/files/home
export PREFIX=/data/data/com.termux/files/usr
export PATH="$PREFIX/bin:/system/bin"
export TMPDIR="$PREFIX/tmp"

WATCH=$HOME/.ha-jarvis/watch.py
VOICE=$HOME/.jarvis-piper/voice-watch.py
HUB=CHANGE_ME_HUB_DIR
PROBE=$HOME/.local/bin/edge-probe-rs
PROBE_ARGS=CHANGE_ME_PROBE_ARGS
LOG=$HOME/.jarvis-boot.log

log() { printf '%s %s\n' "$(date +%s)" "$1" >>"$LOG"; }
running() { pgrep -f "$1" >/dev/null 2>&1; }

termux-wake-lock >/dev/null 2>&1 || :

if [ -f "$WATCH" ] && ! running "$WATCH"; then
  log 'starting home assistant watch'
  nohup setsid "$PREFIX/bin/python3" "$WATCH" </dev/null >>"$HOME/.ha-jarvis/watch.log" 2>&1 &
fi

if [ -f "$VOICE" ] && ! running "$VOICE"; then
  log 'starting voice watch'
  nohup setsid "$PREFIX/bin/python3" -B "$VOICE" </dev/null >/dev/null 2>&1 &
fi

if [ -n "${HUB%%CHANGE_ME*}" ] && [ -x "$HUB/jarvis-control" ] && ! running "$HUB/jarvis-control"; then
  log 'starting control hub'
  (cd "$HUB" && nohup setsid "$HUB/jarvis-control" serve </dev/null >>"$HUB/service.log" 2>&1 &)
fi

if [ -n "${PROBE_ARGS%%CHANGE_ME*}" ] && [ -x "$PROBE" ] && ! running "$PROBE"; then
  log 'starting edge probe'
  nohup setsid "$PROBE" $PROBE_ARGS </dev/null >>"$LOG" 2>&1 &
fi
