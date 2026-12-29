#!/system/bin/sh
# Moves display and nodes snapshots out of the panel backups dir before a panel rollback.
# Old panel versions cannot read them. Never overwrites, safe to re-run.
# Usage: panel-snapshots.sh <panel_backups_dir> <out_dir>
set -eu
umask 077

usage() { echo 'usage: panel-snapshots.sh <panel_backups_dir> <out_dir>' >&2; exit 64; }
die() { echo "panel-snapshots: $1" >&2; exit "${2:-1}"; }

[ $# -eq 2 ] || usage
P=$1
O=$2
for p in "$P" "$O"; do
  case $p in
    /*) ;;
    *) die "not an absolute path: $p" 64 ;;
  esac
  case $p in *..*|*[[:space:]]*) die "bad path: $p" 64 ;; esac
done
[ -d "$P" ] && [ ! -L "$P" ] || die 'backups dir missing'
[ ! -e "$O" ] || die 'out dir already exists'

moved=0
for d in "$P"/*/; do
  [ -f "$d/meta.json" ] || continue
  item=$(sed -n 's/.*"item"[[:space:]]*:[[:space:]]*"\([a-z_]*\)".*/\1/p' "$d/meta.json" | head -1)
  case $item in
    display|nodes) ;;
    *) continue ;;
  esac
  if [ "$moved" = 0 ]; then
    mkdir -p "$O"
    chmod 700 "$O"
  fi
  name=$(basename "$d")
  [ ! -e "$O/$name" ] || die "out dir already has $name"
  mv "$d" "$O/$name"
  printf 'moved %s -> %s\n' "$d" "$O/$name"
  moved=1
done
if [ "$moved" = 0 ]; then
  printf 'nothing to move\n'
fi
