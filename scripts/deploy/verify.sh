#!/system/bin/sh
# Usage: verify.sh -b <backup_dir> [target...]
set -eu
umask 077

usage() { echo 'usage: verify.sh -b <backup_dir> [target...]' >&2; exit 64; }
die() { echo "verify: $1" >&2; exit "${2:-1}"; }

B=
while [ $# -gt 0 ]; do
  case $1 in
    -b) [ $# -ge 2 ] || usage; B=$2; shift 2 ;;
    --) shift; break ;;
    -*) usage ;;
    *) break ;;
  esac
done
[ -n "$B" ] || usage
case $B in
  /*) ;;
  *) die 'backup dir must be absolute' 64 ;;
esac
case $B in *..*|*[[:space:]]*) die 'bad backup dir path' 64 ;; esac

[ -d "$B" ] && [ ! -L "$B" ] || die 'backup dir missing'
[ "$(stat -c %a "$B")" = 700 ] || die 'backup dir mode is not 700'
[ -f "$B/SHA256SUMS" ] && [ -f "$B/METADATA" ] || die 'backup dir has no SHA256SUMS or METADATA'
(cd "$B" && sha256sum -c SHA256SUMS >/dev/null) || die 'backup sums check failed'
printf 'sums=ok\n'

last_deployed() {
  key=$1
  last=
  if [ -f "$B/DEPLOYED" ]; then
    while IFS=' ' read -r ds dt; do
      if [ "$dt" = "$key" ]; then
        last=$ds
      fi
    done <"$B/DEPLOYED"
  fi
  printf '%s' "$last"
}

rc=0
while IFS='|' read -r n p ow ctx; do
  if [ $# -gt 0 ]; then
    skip=1
    for t in "$@"; do
      if [ "$t" = "$p" ]; then
        skip=0
      fi
    done
    [ "$skip" = 0 ] || continue
  fi
  bsum=$(sha256sum "$B/$n" | cut -c1-64)
  status=MISSING
  if [ -f "$p" ]; then
    csum=$(sha256sum "$p" | cut -c1-64)
    if [ "$csum" = "$bsum" ]; then
      status=ORIGINAL
    else
      last=$(last_deployed "$p")
      if [ "$last" = "$csum" ]; then
        status=DEPLOYED
      else
        status=UNKNOWN
      fi
    fi
  fi
  printf '%s status=%s backup_sum=%s meta=%s context=%s\n' "$p" "$status" "$bsum" "$ow" "$ctx"
  case $status in ORIGINAL|DEPLOYED) ;; *) rc=1 ;; esac
done <"$B/METADATA"

if [ -f "$B/NEW" ]; then
  while IFS='|' read -r n p ow ctx; do
    [ -n "$n" ] || continue
    if [ -f "$p" ]; then
      printf '%s status=NEW meta=%s context=%s\n' "$p" "$ow" "$ctx"
    else
      printf '%s status=REMOVED meta=%s context=%s\n' "$p" "$ow" "$ctx"
      rc=1
    fi
  done <"$B/NEW"
fi

if [ -f "$B/PENDING" ]; then
  while IFS=' ' read -r ps pt; do
    [ -n "$ps" ] || continue
    printf 'pending %s expected_sum=%s\n' "$pt" "$ps"
    rc=1
  done <"$B/PENDING"
fi
exit $rc
