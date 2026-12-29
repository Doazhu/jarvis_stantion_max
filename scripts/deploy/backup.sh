#!/system/bin/sh
# Verified backup: new dir mode 0700, SHA256SUMS, snapshot of owner, mode and SELinux context.
# Usage: backup.sh <backup_dir> <file>...
set -eu
umask 077

usage() { echo 'usage: backup.sh <backup_dir> <file>...' >&2; exit 64; }
die() { echo "backup: $1" >&2; exit "${2:-1}"; }
name_of() { printf '%s' "$1" | sed 's|^/||; s|/|_|g'; }

[ $# -ge 2 ] || usage
B=$1
shift
case $B in
  /*) ;;
  *) die 'backup dir must be absolute' 64 ;;
esac
case $B in *..*|*[[:space:]]*) die 'bad backup dir path' 64 ;; esac

names=''
for f in "$@"; do
  case $f in
    /*) ;;
    *) die "not an absolute path: $f" 64 ;;
  esac
  case $f in *..*|*[[:space:]]*) die "bad file path: $f" 64 ;; esac
  [ -f "$f" ] || die "not a regular file: $f"
  [ ! -L "$f" ] || die "symlink refused: $f"
  [ -r "$f" ] || die "not readable: $f"
  n=$(name_of "$f")
  case " $names " in *" $n "*) die "name collision: $f" ;; esac
  names="$names $n"
done

if [ -e "$B" ]; then
  [ -d "$B" ] && [ ! -L "$B" ] || die 'backup path is not a directory'
  [ -z "$(ls -A "$B")" ] || die 'backup dir not empty, refusing to overwrite'
fi
mkdir -p "$B"
chmod 700 "$B"
[ "$(stat -c %a "$B")" = 700 ] || die 'cannot set mode 700 on backup dir'

: >"$B/SHA256SUMS"
: >"$B/METADATA"
for f in "$@"; do
  n=$(name_of "$f")
  cp -p "$f" "$B/$n"
  src_sum=$(sha256sum "$f" | cut -c1-64)
  dst_sum=$(sha256sum "$B/$n" | cut -c1-64)
  [ "$src_sum" = "$dst_sum" ] || die "copy mismatch: $f"
  ow=$(stat -c '%u %g %a' "$f" 2>/dev/null || :)
  [ -n "$ow" ] || die "stat failed: $f"
  ow2=$(stat -c '%u %g %a' "$B/$n" 2>/dev/null || :)
  [ "$ow" = "$ow2" ] || die "owner or mode not preserved: $f"
  ctx=$(ls -Zd "$f" 2>/dev/null | sed 's/[[:space:]].*//')
  [ -n "$ctx" ] || ctx=-
  printf '%s  %s\n' "$dst_sum" "$n" >>"$B/SHA256SUMS"
  printf '%s|%s|%s|%s\n' "$n" "$f" "$ow" "$ctx" >>"$B/METADATA"
done

(cd "$B" && sha256sum -c SHA256SUMS >/dev/null) || die 'backup sums check failed'
printf 'backup=%s files=%d ok\n' "$B" "$#"
