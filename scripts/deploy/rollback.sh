#!/system/bin/sh
# Restores one file from a verified backup. Checks backup sums and the current file sum,
# never deletes the backup, safe to re-run.
# Usage: rollback.sh -b <backup_dir> <target>
set -eu
umask 077

usage() { echo 'usage: rollback.sh -b <backup_dir> <target>' >&2; exit 64; }
die() { echo "rollback: $1" >&2; exit "${2:-1}"; }

B=
while [ $# -gt 0 ]; do
  case $1 in
    -b) [ $# -ge 2 ] || usage; B=$2; shift 2 ;;
    --) shift; break ;;
    -*) usage ;;
    *) break ;;
  esac
done
[ $# -eq 1 ] || usage
TARGET=$1
[ -n "$B" ] || usage
for p in "$B" "$TARGET"; do
  case $p in
    /*) ;;
    *) die "not an absolute path: $p" 64 ;;
  esac
  case $p in *..*|*[[:space:]]*) die "bad path: $p" 64 ;; esac
done

[ -d "$B" ] && [ ! -L "$B" ] || die 'backup dir missing'
[ "$(stat -c %a "$B")" = 700 ] || die 'backup dir mode is not 700'
[ -f "$B/SHA256SUMS" ] && [ -f "$B/METADATA" ] || die 'backup dir has no SHA256SUMS or METADATA'
(cd "$B" && sha256sum -c SHA256SUMS >/dev/null) || die 'backup sums check failed'

found=0
while IFS='|' read -r n p ow ctx; do
  if [ "$p" = "$TARGET" ]; then
    [ "$found" = 0 ] || die 'duplicate backup entry for target'
    BN=$n
    OW=$ow
    CTX=$ctx
    found=1
  fi
done <"$B/METADATA"
[ "$found" = 1 ] || die 'no backup entry for target'

bsum=$(sha256sum "$B/$BN" | cut -c1-64)
cur=missing
if [ -f "$TARGET" ]; then
  [ ! -L "$TARGET" ] || die 'target is a symlink'
  cur=$(sha256sum "$TARGET" | cut -c1-64)
fi
if [ "$cur" = "$bsum" ]; then
  printf 'already rolled back: %s\n' "$TARGET"
  exit 0
fi
if [ "$cur" != missing ]; then
  [ -f "$B/DEPLOYED" ] || die 'no DEPLOYED record for target, refusing'
  last=$(grep "  $TARGET\$" "$B/DEPLOYED" | tail -1 | cut -d' ' -f1 || :)
  [ -n "$last" ] || die 'no DEPLOYED record for target, refusing'
  [ "$last" = "$cur" ] || die 'current file was changed after the deploy, refusing'
fi

uid=${OW%% *}
rest=${OW#* }
gid=${rest%% *}
mode=${rest#* }
if [ -f "$TARGET" ]; then
  [ "$(stat -c '%u %g' "$TARGET")" = "$uid $gid" ] || [ "$(id -u)" = 0 ] || die 'cannot set owner: not root'
fi

dir=$(dirname "$TARGET")
dev1=$(stat -c %d "$dir")
tmp=$(mktemp "$dir/.rollback.XXXXXX") || die 'cannot create temp file'
trap 'rm -f "$tmp"' EXIT INT TERM
cp "$B/$BN" "$tmp" || die 'copy from backup failed'
chmod "$mode" "$tmp"
if [ "$(id -u)" = 0 ]; then
  chown "$uid:$gid" "$tmp" || die 'chown failed'
fi
[ "$(sha256sum "$tmp" | cut -c1-64)" = "$bsum" ] || die 'temp file sum mismatch'
if [ "$CTX" != - ] && command -v chcon >/dev/null 2>&1; then
  chcon "$CTX" "$tmp" || die 'chcon failed'
fi
[ "$(stat -c %d "$dir")" = "$dev1" ] || die 'target directory changed during rollback'
if [ -f "$TARGET" ] && [ "$cur" != missing ]; then
  [ "$(sha256sum "$TARGET" | cut -c1-64)" = "$cur" ] || die 'target changed during rollback'
fi

mv -f "$tmp" "$TARGET" || die 'rename failed'
[ "$(sha256sum "$TARGET" | cut -c1-64)" = "$bsum" ] || die 'post-rollback sum mismatch'
[ "$(stat -c %a "$TARGET")" = "$mode" ] || die 'post-rollback mode mismatch'
printf 'rolled_back target=%s sum=%s\n' "$TARGET" "$bsum"
