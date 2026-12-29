#!/system/bin/sh
# Atomic deploy of one file. Refuses without a fresh verified backup and a matching sum
# of the candidate. Replaces via a temp file in the target directory and rename.
# Usage: deploy.sh -b <backup_dir> -s <sums_file> <candidate> <target>
set -eu
umask 077

usage() { echo 'usage: deploy.sh -b <backup_dir> -s <sums_file> <candidate> <target>' >&2; exit 64; }
die() { echo "deploy: $1" >&2; exit "${2:-1}"; }

B= S=
while [ $# -gt 0 ]; do
  case $1 in
    -b) [ $# -ge 2 ] || usage; B=$2; shift 2 ;;
    -s) [ $# -ge 2 ] || usage; S=$2; shift 2 ;;
    --) shift; break ;;
    -*) usage ;;
    *) break ;;
  esac
done
[ $# -eq 2 ] || usage
CAND=$1
TARGET=$2
[ -n "$B" ] && [ -n "$S" ] || usage
for p in "$B" "$S" "$CAND" "$TARGET"; do
  case $p in
    /*) ;;
    *) die "not an absolute path: $p" 64 ;;
  esac
  case $p in *..*|*[[:space:]]*) die "bad path: $p" 64 ;; esac
done
[ -f "$CAND" ] && [ ! -L "$CAND" ] || die 'candidate is not a regular file'
[ -f "$TARGET" ] && [ ! -L "$TARGET" ] || die 'target is not a regular file'
[ -f "$S" ] && [ ! -L "$S" ] || die 'sums file is not a regular file'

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

cur=$(sha256sum "$TARGET" | cut -c1-64)
bk=$(sha256sum "$B/$BN" | cut -c1-64)
[ "$cur" = "$bk" ] || die 'backup is stale: current target differs from backup, refresh it'

cn=$(basename "$CAND")
want=$(grep "  $cn\$" "$S" | cut -d' ' -f1 || :)
[ "${#want}" = 64 ] || die "no unique sum for $cn in sums file"
case $want in *[!0-9a-f]*) die "bad sum for $cn in sums file" ;; esac
got=$(sha256sum "$CAND" | cut -c1-64)
[ "$got" = "$want" ] || die 'candidate does not match its sum'

uid=${OW%% *}
rest=${OW#* }
gid=${rest%% *}
mode=${rest#* }
[ "$(stat -c '%u %g' "$TARGET")" = "$uid $gid" ] || [ "$(id -u)" = 0 ] || die 'cannot set owner: not root'

dir=$(dirname "$TARGET")
sz=$(wc -c <"$CAND" | tr -d '[:space:]')
avail=$(df -Pk "$dir" 2>/dev/null | sed -n 2p | tr -s ' ' ' ' | sed 's/^ //' | cut -d' ' -f4)
case $avail in ''|*[!0-9]*) die 'cannot check free space' ;; esac
[ "$avail" -gt $((sz / 1024 + 1024)) ] || die "not enough space: need=$((sz / 1024 + 1024))k avail=${avail}k"

dev1=$(stat -c %d "$dir")
tmp=$(mktemp "$dir/.deploy.XXXXXX") || die 'cannot create temp file'
trap 'rm -f "$tmp"' EXIT INT TERM
cp "$CAND" "$tmp" || die 'copy to temp failed'
chmod "$mode" "$tmp"
if [ "$(id -u)" = 0 ]; then
  chown "$uid:$gid" "$tmp" || die 'chown failed'
fi
[ "$(sha256sum "$tmp" | cut -c1-64)" = "$want" ] || die 'temp file sum mismatch'
if [ "$CTX" != - ] && command -v chcon >/dev/null 2>&1; then
  chcon "$CTX" "$tmp" || die 'chcon failed'
fi
[ "$(stat -c %d "$dir")" = "$dev1" ] || die 'target directory changed during deploy'
[ "$(sha256sum "$TARGET" | cut -c1-64)" = "$cur" ] || die 'target changed during deploy'

mv -f "$tmp" "$TARGET" || die 'rename failed'
[ "$(sha256sum "$TARGET" | cut -c1-64)" = "$want" ] || die 'post-deploy sum mismatch'
[ "$(stat -c %a "$TARGET")" = "$mode" ] || die 'post-deploy mode mismatch'
printf '%s  %s\n' "$want" "$TARGET" >>"$B/DEPLOYED"
printf 'deployed target=%s sum=%s\n' "$TARGET" "$want"
