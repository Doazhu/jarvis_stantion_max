#!/system/bin/sh
# Usage: deploy.sh -b <backup_dir> -s <sums_file> [--new --mode <0755> --owner <uid:gid> --context <ctx>] <candidate> <target>
set -eu
umask 077

usage() { echo 'usage: deploy.sh -b <backup_dir> -s <sums_file> [--new --mode <0755> --owner <uid:gid> --context <ctx>] <candidate> <target>' >&2; exit 64; }
die() { echo "deploy: $1" >&2; exit "${2:-1}"; }
name_of() { printf '%s' "$1" | sed 's|^/||; s|/|_|g'; }
mode_plain() {
  case $1 in
    0???) printf '%s' "${1#0}" ;;
    *) printf '%s' "$1" ;;
  esac
}

B= S= NEW=0 MODE= OWNER= CTX=
while [ $# -gt 0 ]; do
  case $1 in
    -b) [ $# -ge 2 ] || usage; B=$2; shift 2 ;;
    -s) [ $# -ge 2 ] || usage; S=$2; shift 2 ;;
    --new) NEW=1; shift ;;
    --mode) [ $# -ge 2 ] || usage; MODE=$2; shift 2 ;;
    --owner) [ $# -ge 2 ] || usage; OWNER=$2; shift 2 ;;
    --context) [ $# -ge 2 ] || usage; CTX=$2; shift 2 ;;
    --) shift; break ;;
    -*) usage ;;
    *) break ;;
  esac
done
[ $# -eq 2 ] || usage
CAND=$1
TARGET=$2
[ -n "$B" ] && [ -n "$S" ] || usage
[ "$NEW" = 1 ] || { [ -z "$MODE$OWNER$CTX" ] || die 'mode, owner and context require --new'; }
[ "$NEW" = 0 ] || [ -n "$MODE" ] || usage
for p in "$B" "$S" "$CAND" "$TARGET"; do
  case $p in
    /*) ;;
    *) die "not an absolute path: $p" 64 ;;
  esac
  case $p in *..*|*[[:space:]]*) die "bad path: $p" 64 ;; esac
done
[ -f "$CAND" ] && [ ! -L "$CAND" ] || die 'candidate is not a regular file'
[ -f "$S" ] && [ ! -L "$S" ] || die 'sums file is not a regular file'
if [ "$NEW" = 1 ]; then
  [ ! -e "$TARGET" ] && [ ! -L "$TARGET" ] || die 'target already exists, deploy without --new'
else
  [ -f "$TARGET" ] && [ ! -L "$TARGET" ] || die 'target is not a regular file'
fi
case $MODE in ''|0|[0-7]|[0-7][0-7]|[0-7][0-7][0-7]|0[0-7][0-7][0-7]) ;; *) die 'bad mode' 64 ;; esac
if [ -n "$OWNER" ]; then
  case $OWNER in
    *[!0-9:]*) die 'bad owner, expected uid:gid' 64 ;;
  esac
  ou=${OWNER%%:*}
  og=${OWNER##*:}
  case "$ou$og" in
    ''|*[!0-9]*) die 'bad owner, expected uid:gid' 64 ;;
  esac
  [ "$OWNER" = "$ou:$og" ] || die 'bad owner, expected uid:gid' 64
fi
case $CTX in
  '') ;;
  *[[:space:]]*) die 'bad context' 64 ;;
esac

[ -d "$B" ] && [ ! -L "$B" ] || die 'backup dir missing'
[ "$(stat -c %a "$B")" = 700 ] || die 'backup dir mode is not 700'
[ -f "$B/SHA256SUMS" ] && [ -f "$B/METADATA" ] || die 'backup dir has no SHA256SUMS or METADATA'
(cd "$B" && sha256sum -c SHA256SUMS >/dev/null) || die 'backup sums check failed'

take_lock() {
  if ! mkdir "$B/.lock" 2>/dev/null; then
    lp=$(cat "$B/.lock/pid" 2>/dev/null || :)
    case $lp in *[!0-9]*|'') lp=0 ;; esac
    if [ "$lp" -gt 0 ] && kill -0 "$lp" 2>/dev/null; then
      die "another deploy or rollback is running: pid $lp" 3
    fi
    rm -rf "$B/.lock"
    mkdir "$B/.lock" 2>/dev/null || die 'cannot lock backup dir'
  fi
  printf '%s\n' $$ >"$B/.lock/pid"
}
take_lock
cleanup() {
  if [ "$(cat "$B/.lock/pid" 2>/dev/null || :)" = "$$" ]; then rm -rf "$B/.lock"; fi
  if [ -n "${tmp:-}" ]; then rm -f "$tmp" "${tmp_filter:-}"; fi
}
trap cleanup EXIT

if [ -f "$B/PENDING" ]; then
  while IFS=' ' read -r ps pt; do
    if [ "$pt" = "$TARGET" ]; then
      die 'unfinished deploy record exists, run rollback first'
    fi
  done <"$B/PENDING"
fi

uid= gid= mode= newctx=
if [ "$NEW" = 0 ]; then
  found=0
  while IFS='|' read -r n p ow ctx; do
    if [ "$p" = "$TARGET" ]; then
      [ "$found" = 0 ] || die 'duplicate backup entry for target'
      BN=$n
      OW=$ow
      CTX2=$ctx
      found=1
    fi
  done <"$B/METADATA"
  [ "$found" = 1 ] || die 'no backup entry for target'
  uid=${OW%% *}
  rest=${OW#* }
  gid=${rest%% *}
  mode=${rest#* }
  cur=$(sha256sum "$TARGET" | cut -c1-64)
  bk=$(sha256sum "$B/$BN" | cut -c1-64)
  [ "$cur" = "$bk" ] || die 'backup is stale: current target differs from backup, refresh it'
else
  if [ -n "$OWNER" ]; then
    uid=${OWNER%%:*}
    gid=${OWNER##*:}
  else
    uid=$(id -u)
    gid=$(id -g)
  fi
  mode=$(mode_plain "$MODE")
  CTX2=${CTX:--}
  cur=new
fi

cn=$(basename "$CAND")
want=
while IFS=' ' read -r s n; do
  if [ "$n" = "$cn" ]; then
    [ -z "$want" ] || die "ambiguous sum for $cn in sums file"
    want=$s
  fi
done <"$S"
[ "${#want}" = 64 ] || die "no sum for $cn in sums file"
case $want in *[!0-9a-f]*) die "bad sum for $cn in sums file" ;; esac
got=$(sha256sum "$CAND" | cut -c1-64)
[ "$got" = "$want" ] || die 'candidate does not match its sum'

if [ "$(id -u)" != 0 ]; then
  if [ "$NEW" = 1 ]; then
    [ "$uid:$gid" = "$(id -u):$(id -g)" ] || die 'cannot set owner: not root'
  else
    [ "$(stat -c '%u %g' "$TARGET")" = "$uid $gid" ] || die 'cannot set owner: not root'
  fi
fi

dir=$(dirname "$TARGET")
sz=$(wc -c <"$CAND" | tr -d '[:space:]')
avail=$(df -Pk "$dir" 2>/dev/null | sed -n 2p | tr -s ' ' ' ' | sed 's/^ //' | cut -d' ' -f4)
case $avail in ''|*[!0-9]*) die 'cannot check free space' ;; esac
[ "$avail" -gt $((sz / 1024 + 1024)) ] || die "not enough space: need=$((sz / 1024 + 1024))k avail=${avail}k"

dev1=$(stat -c %d "$dir")
tmp=$(mktemp "$dir/.deploy.XXXXXX") || die 'cannot create temp file'
tmp_filter=$(mktemp "$dir/.deploy.XXXXXX") || die 'cannot create temp file'
trap 'exit 130' INT
trap 'exit 143' TERM
trap 'exit 129' HUP
cp "$CAND" "$tmp" || die 'copy to temp failed'
chmod "$mode" "$tmp"
if [ "$(id -u)" = 0 ]; then
  chown "$uid:$gid" "$tmp" || die 'chown failed'
fi
[ "$(sha256sum "$tmp" | cut -c1-64)" = "$want" ] || die 'temp file sum mismatch'
if [ "$CTX2" != - ] && command -v chcon >/dev/null 2>&1; then
  chcon "$CTX2" "$tmp" || die 'chcon failed'
fi
[ "$(stat -c %d "$dir")" = "$dev1" ] || die 'target directory changed during deploy'
if [ "$NEW" = 0 ]; then
  [ "$(sha256sum "$TARGET" | cut -c1-64)" = "$cur" ] || die 'target changed during deploy'
fi

if [ "$NEW" = 1 ] && [ -f "$B/NEW" ]; then
  new_row=0
  while IFS='|' read -r n p ow ctx; do
    if [ "$p" = "$TARGET" ]; then
      new_row=1
    fi
  done <"$B/NEW"
  if [ "$new_row" = 1 ]; then
    : >"$tmp_filter"
    while IFS='|' read -r n p rest; do
      if [ "$p" != "$TARGET" ]; then
        printf '%s|%s|%s\n' "$n" "$p" "$rest" >>"$tmp_filter"
      fi
    done <"$B/NEW"
    if [ -s "$tmp_filter" ]; then
      cp "$tmp_filter" "$B/NEW"
    else
      : >"$B/NEW"
    fi
  fi
fi

printf '%s  %s\n' "$want" "$TARGET" >>"$B/PENDING"
if [ "$NEW" = 1 ]; then printf '%s|%s|%s %s %s|%s\n' "$(name_of "$TARGET")" "$TARGET" "$uid" "$gid" "$mode" "$CTX2" >>"$B/NEW"; fi
mv -f "$tmp" "$TARGET" || die 'rename failed'
sync
[ "$(sha256sum "$TARGET" | cut -c1-64)" = "$want" ] || die 'post-deploy sum mismatch'
[ "$(stat -c %a "$TARGET")" = "$mode" ] || die 'post-deploy mode mismatch'
printf '%s  %s\n' "$want" "$TARGET" >>"$B/DEPLOYED"
if [ -f "$B/PENDING" ]; then
  : >"$tmp_filter"
  while IFS=' ' read -r ps pt; do
    [ "$pt" = "$TARGET" ] || printf '%s  %s\n' "$ps" "$pt" >>"$tmp_filter"
  done <"$B/PENDING"
  if [ -s "$tmp_filter" ]; then
    cp "$tmp_filter" "$B/PENDING"
  else
    : >"$B/PENDING"
  fi
fi
rm -f "$tmp_filter"
printf 'deployed target=%s sum=%s\n' "$TARGET" "$want"
