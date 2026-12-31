#!/system/bin/sh
# Run once, detached, before the existing watchdog loop. The installer seeds
# studio-boot.id with the current boot ID. Never run the takeover on install.
set -eu
umask 077
[ "$#" = 2 ] && [ "$(id -u)" = 0 ] || exit 1
A=$(dirname "$0")
SB=$1
BD=$2
case "$SB" in /*/start-bridge.sh) ;; *) exit 1 ;; esac
case "$BD" in /*) ;; *) exit 1 ;; esac
[ -d "$A" ] && [ ! -L "$A" ] && [ "$(stat -c '%u:%a' "$A")" = 0:700 ] || exit 1
cd "$A"
boot=$(cat /proc/sys/kernel/random/boot_id)
case "$boot" in ''|*[!0-9a-f-]*) exit 1 ;; esac
[ "${#boot}" = 36 ] || exit 1
marker=studio-boot.id
[ -f "$marker" ] && [ ! -L "$marker" ] && [ "$(stat -c '%u:%a' "$marker")" = 0:600 ] || exit 1
[ "$(cat "$marker")" != "$boot" ] || exit 0
lock=".studio-start.$boot"
mkdir "$lock" 2>/dev/null || exit 0
trap 'rmdir "$lock" 2>/dev/null || :' EXIT
[ "$(cat "$marker")" != "$boot" ] || exit 0
[ -x ./jarvis-control ] && [ ! -L ./jarvis-control ] && [ "$(stat -c '%u:%a' ./jarvis-control)" = 0:700 ] || exit 1
printf '%s\n' "$boot" >"$lock/id"
mv -f "$lock/id" "$marker"
rmdir "$lock"
trap - EXIT

running() {
    for p in $(pgrep -x "$1" 2>/dev/null || :); do
        [ "$(readlink "/proc/$p/exe" 2>/dev/null || :)" != "$2" ] || return 0
    done
    return 1
}
healthy() {
    printf 'GET /healthz HTTP/1.0\r\n\r\n' | timeout 3 toybox nc -w 2 127.0.0.1 "$1" 2>/dev/null | grep -q ' 200 '
}
enabled() {
    [ -f "$marker" ] && [ "$(cat "$marker")" = "$boot" ]
}
# Agent reconnects to the hub on its own. Delayed Wi-Fi must not disable
# the screen for the rest of the boot, or block the existing router loop.
starts=0
while enabled && ! running jarvis-control "$A/jarvis-control"; do
    [ "$starts" -lt 3 ] || exit 1
    starts=$((starts+1))
    setsid "$A/jarvis-control" serve </dev/null >/dev/null 2>&1 &
    sleep 5
done
while enabled; do
    running quasar-bridge "$BD/quasar-bridge" && exit 0
    if running jarvis-control "$A/jarvis-control" && healthy 8090 && healthy 18095; then
        [ -x "$SB" ] && [ ! -L "$SB" ] && [ -d "$BD" ] && [ ! -L "$BD" ] || exit 1
        [ "$(stat -c '%u:%a' "$SB")" = 0:700 ] || exit 1
        [ -f studio-boot.sha256 ] && [ ! -L studio-boot.sha256 ] || exit 1
        sha256sum "$SB" "$BD/quasar-bridge" | cmp -s - studio-boot.sha256 || exit 1
        enabled || exit 0
        # The installed supervisor owns stock detection, takeover and fallback.
        exec "$SB" --take-over "$BD"
    fi
    sleep 5
done
