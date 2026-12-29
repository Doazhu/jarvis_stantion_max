#!/system/bin/sh
# Usage: rollback.sh -b <backup_dir> <target>
set -eu
umask 077

usage() { echo 'usage: rollback.sh -b <backup_dir> <target>' >&2; exit 64; }
die() { echo "rollback: $1" >&2; exit "${2:-1}"; }
name_of() { printf '%s' "$1" | sed 's|^/||; s|/|_|g'; }
drop_pending() {
  key=$1
  [ -f "$B/PENDING" ] || return 0
  : >"$B/.pending.tmp"
  while IFS=' ' read -r ps rest; do
    [ -n "$ps" ] || continue
    if [ "$rest" = "$key" ]; then
      continue
    fi
    printf '%s  %s\n' "$ps" "$rest" >>"$B/.pending.tmp"
  done <"$B/PENDING"
  if [ -s "$B/.pending.tmp" ]; then
    cp "$B/.pending.tmp" "$B/PENDING"
  else
    : >"$B/PENDING"
  fi
  rm -f "$B/.pending.tmp"
}
drop_new() {
  key=$1
  [ -f "$B/NEW" ] || return 0
  : >"$B/.new.tmp"
  while IFS='|' read -r n p rest; do
    [ -n "$n" ] || continue
    if [ "$p" = "$key" ]; then
      continue
    fi
    printf '%s|%s|%s\n' "$n" "$p" "$rest" >>"$B/.new.tmp"
  done <"$B/NEW"
  if [ -s "$B/.new.tmp" ]; then
    cp "$B/.new.tmp" "$B/NEW"
  else
    : >"$B/NEW"
  fi
  rm -f "$B/.new.tmp"
}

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
  if [ -n "${tmp:-}" ]; then rm -f "$tmp"; fi
}
trap cleanup EXIT

pending=
if [ -f "$B/PENDING" ]; then
  while IFS=' ' read -r ps pt; do
    if [ "$pt" = "$TARGET" ]; then
      [ -z "$pending" ] || die 'duplicate PENDING record for target'
      pending=$ps
    fi
  done <"$B/PENDING"
fi

is_new=0
if [ -f "$B/NEW" ]; then
  while IFS='|' read -r n p ow ctx; do
    if [ "$p" = "$TARGET" ]; then
      [ "$is_new" = 0 ] || die 'duplicate NEW record for target'
      is_new=1
    fi
  done <"$B/NEW"
fi

if [ "$is_new" = 1 ]; then
  if [ ! -e "$TARGET" ] && [ ! -L "$TARGET" ]; then
    printf 'already rolled back (new): %s\n' "$TARGET"
    drop_pending "$TARGET"
    drop_new "$TARGET"
    exit 0
  fi
  [ ! -L "$TARGET" ] || die 'target is a symlink'
  [ -f "$TARGET" ] || die 'target is not a regular file'
  cur=$(sha256sum "$TARGET" | cut -c1-64)
  if [ -n "$pending" ]; then
    [ "$cur" = "$pending" ] || die 'current file was changed after the deploy, refusing'
  else
    last=
    if [ -f "$B/DEPLOYED" ]; then
      while IFS=' ' read -r ds dt; do
        if [ "$dt" = "$TARGET" ]; then
          last=$ds
        fi
      done <"$B/DEPLOYED"
    fi
    [ -n "$last" ] || die 'no PENDING or DEPLOYED record for new target, refusing'
    [ "$cur" = "$last" ] || die 'current file was changed after the deploy, refusing'
  fi
  mv "$TARGET" "$B/$(name_of "$TARGET")" || die 'move to backup failed'
  sync
  drop_pending "$TARGET"
  drop_new "$TARGET"
  printf 'rolled_back target=%s moved_to_backup\n' "$TARGET"
  exit 0
fi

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
if [ "$found" = 0 ] && [ ! -e "$TARGET" ] && [ ! -L "$TARGET" ] && [ -f "$B/$(name_of "$TARGET")" ]; then
  printf 'already rolled back (new): %s\n' "$TARGET"
  exit 0
fi
[ "$found" = 1 ] || die 'no backup entry for target'

bsum=$(sha256sum "$B/$BN" | cut -c1-64)
cur=missing
if [ -e "$TARGET" ] || [ -L "$TARGET" ]; then
  [ ! -L "$TARGET" ] || die 'target is a symlink'
  [ -f "$TARGET" ] || die 'target is not a regular file'
  cur=$(sha256sum "$TARGET" | cut -c1-64)
fi
if [ "$cur" = "$bsum" ]; then
  printf 'already rolled back: %s\n' "$TARGET"
  drop_pending "$TARGET"
  exit 0
fi
if [ -n "$pending" ]; then
  [ "$cur" != missing ] || die 'target vanished during a pending deploy, refusing'
  [ "$pending" = "$cur" ] || die 'current file was changed after the deploy, refusing'
elif [ "$cur" != missing ]; then
  [ -f "$B/DEPLOYED" ] || die 'no DEPLOYED record for target, refusing'
  last=
  while IFS=' ' read -r ds dt; do
    if [ "$dt" = "$TARGET" ]; then
      last=$ds
    fi
  done <"$B/DEPLOYED"
  [ -n "$last" ] || die 'no DEPLOYED record for target, refusing'
  [ "$last" = "$cur" ] || die 'current file was changed after the deploy, refusing'
fi

uid=${OW%% *}
rest=${OW#* }
gid=${rest%% *}
mode=${rest#* }
if [ -e "$TARGET" ]; then
  [ "$(stat -c '%u %g' "$TARGET")" = "$uid $gid" ] || [ "$(id -u)" = 0 ] || die 'cannot set owner: not root'
fi

dir=$(dirname "$TARGET")
dev1=$(stat -c %d "$dir")
tmp=$(mktemp "$dir/.rollback.XXXXXX") || die 'cannot create temp file'
trap 'exit 130' INT
trap 'exit 143' TERM
trap 'exit 129' HUP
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
if [ "$cur" != missing ]; then
  [ "$(sha256sum "$TARGET" | cut -c1-64)" = "$cur" ] || die 'target changed during rollback'
fi

mv -f "$tmp" "$TARGET" || die 'rename failed'
sync
[ "$(sha256sum "$TARGET" | cut -c1-64)" = "$bsum" ] || die 'post-rollback sum mismatch'
[ "$(stat -c %a "$TARGET")" = "$mode" ] || die 'post-rollback mode mismatch'
drop_pending "$TARGET"
printf 'rolled_back target=%s sum=%s\n' "$TARGET" "$bsum"
