#!/system/bin/sh
# Usage: bridge-listen.sh prepare [--bin <bridge>] <dir> <config>... | bridge-listen.sh check <config>...
set -eu
umask 077

die() { echo "bridge-listen: $1" >&2; exit "${2:-1}"; }

check_path() {
  case $1 in
    /*) ;;
    *) die "not an absolute path: $1" 64 ;;
  esac
  case $1 in *..*|*[[:space:]]*) die "bad path: $1" 64 ;; esac
}

listen_value() {
  sed -n 's|^  "listen": "\([^"]*\):8443",\{0,1\}$|\1|p' "$1"
}

prepare_one() {
  cfg=$1
  idx=$2
  check_path "$cfg"
  [ -f "$cfg" ] && [ ! -L "$cfg" ] || die "not a regular file: $cfg"
  lc=$(grep -c '"listen"' "$cfg" 2>/dev/null || :)
  [ "$lc" = 1 ] || die "listen occurrences not 1: $cfg"
  c1=$(grep -c '^  "listen": "[^"]*:8443",$' "$cfg" 2>/dev/null || :)
  c2=$(grep -c '^  "listen": "[^"]*:8443"$' "$cfg" 2>/dev/null || :)
  case "$c1$c2" in
    10|01) ;;
    *) die "listen line not found or ambiguous: $cfg" ;;
  esac
  host=$(listen_value "$cfg")
  [ -n "$host" ] || die "cannot read listen value: $cfg"
  name=listen-$idx
  cand=$tmp/$name
  if [ "$c1" = 1 ]; then
    sed 's|^  "listen": "[^"]*:8443",$|  "listen": "127.0.0.1:8443",|' "$cfg" >"$cand"
    newline='  "listen": "127.0.0.1:8443",'
  else
    sed 's|^  "listen": "[^"]*:8443"$|  "listen": "127.0.0.1:8443"|' "$cfg" >"$cand"
    newline='  "listen": "127.0.0.1:8443"'
  fi
  if [ "$host" = 127.0.0.1 ]; then
    cmp -s "$cfg" "$cand" || die "no-change copy differs: $cfg"
    printf '%s: без изменений\n' "$cfg"
    printf '%s|%s\n' "$name" "$cfg" >>"$tmp/MAP"
    sha256sum "$cand" | sed "s| .*/| |" >>"$tmp/SHA256SUMS"
    return 0
  fi
  k=$(grep -n '^  "listen": "[^"]*:8443",\{0,1\}$' "$cfg" | cut -d: -f1)
  [ "$k" -ge 1 ] 2>/dev/null || die "cannot locate listen line: $cfg"
  [ "$(wc -l <"$cfg" | tr -d '[:space:]')" = "$(wc -l <"$cand" | tr -d '[:space:]')" ] || die "line count changed: $cfg"
  if [ "$k" -gt 1 ]; then
    sed -n "1,$((k - 1))p" "$cfg" >"$tmp/a"
    sed -n "1,$((k - 1))p" "$cand" >"$tmp/b"
    cmp -s "$tmp/a" "$tmp/b" || die "more than one changed line: $cfg"
  fi
  total=$(wc -l <"$cfg" | tr -d '[:space:]')
  if [ "$k" -lt "$total" ]; then
    sed -n "$((k + 1)),\$p" "$cfg" >"$tmp/a"
    sed -n "$((k + 1)),\$p" "$cand" >"$tmp/b"
    cmp -s "$tmp/a" "$tmp/b" || die "more than one changed line: $cfg"
  fi
  [ "$(sed -n "${k}p" "$cand")" = "$newline" ] || die "changed line is wrong: $cfg"
  oldline=$(sed -n "${k}p" "$cfg")
  so=$(wc -c <"$cfg" | tr -d '[:space:]')
  sc=$(wc -c <"$cand" | tr -d '[:space:]')
  want=$((so + ${#newline} - ${#oldline}))
  [ "$sc" = "$want" ] || die "size difference does not match the line change: $cfg"
  printf '%s\n' "$cfg" >>"$tmp/DONE"
  printf '%s|%s\n' "$name" "$cfg" >>"$tmp/MAP"
  sha256sum "$cand" | sed "s| .*/| |" >>"$tmp/SHA256SUMS"
}

cmd=${1:-}
[ -n "$cmd" ] || die 'usage: bridge-listen.sh prepare [--bin <bridge>] <dir> <config>... | bridge-listen.sh check <config>...' 64
shift

BIN=
if [ "$cmd" = prepare ]; then
  if [ "${1:-}" = --bin ]; then
    [ $# -ge 2 ] || die '--bin requires a path' 64
    BIN=$2
    shift 2
  fi
  [ $# -ge 2 ] || die 'prepare needs <dir> <config>...' 64
  D=$1
  shift
  check_path "$D"
  [ ! -e "$D" ] && [ ! -L "$D" ] || die "dir already exists: $D"
  for f in "$@"; do
    check_path "$f"
  done
  td=${D%/*}
  [ -n "$td" ] || td=/
  tmp=$(mktemp -d "$td/.listen.XXXXXX") || die 'cannot create temp dir'
  probe=
  trap 'rm -rf "$tmp"; [ -z "$probe" ] || rm -f "$probe"' EXIT
  trap 'exit 130' INT
  trap 'exit 143' TERM
  trap 'exit 129' HUP
  : >"$tmp/MAP"
  : >"$tmp/SHA256SUMS"
  idx=0
  for f in "$@"; do
    idx=$((idx + 1))
    prepare_one "$f" "$idx"
  done
  if [ -n "$BIN" ]; then
    [ -x "$BIN" ] && [ ! -L "$BIN" ] || die "bridge binary is not executable: $BIN"
    while IFS='|' read -r n p; do
      probe=$(mktemp "$(dirname "$p")/.listen-check.XXXXXX") || die "cannot create check file next to $p"
      cat "$tmp/$n" >"$probe"
      if "$BIN" -config "$probe" -check-config >/dev/null 2>&1; then
        rc=0
      else
        rc=$?
      fi
      rm -f "$probe"
      probe=
      echo "check-config $n rc=$rc"
      [ "$rc" = 0 ] || die "bridge rejected candidate $n"
    done <"$tmp/MAP"
  fi
  mkdir -m 700 "$D" || die "cannot create dir: $D"
  while IFS='|' read -r n p; do
    cp "$tmp/$n" "$D/$n" || die "cannot copy candidate"
    chmod 600 "$D/$n"
  done <"$tmp/MAP"
  cp "$tmp/SHA256SUMS" "$D/SHA256SUMS" || die "cannot copy sums"
  cp "$tmp/MAP" "$D/MAP" || die "cannot copy map"
  [ "$(stat -c %a "$D")" = 700 ] || die "dir mode is not 700"
  echo "prepared dir=$D candidates=$idx"
  exit 0
fi

if [ "$cmd" = check ]; then
  [ $# -ge 1 ] || die 'check needs <config>...' 64
  bad=0
  for f in "$@"; do
    check_path "$f"
    [ -f "$f" ] && [ ! -L "$f" ] || die "not a regular file: $f"
    lc=$(grep -c '"listen"' "$f" 2>/dev/null || :)
    [ "$lc" = 1 ] || die "listen occurrences not 1: $f"
    v=$(sed -n 's|.*"listen": "\([^"]*\)".*|\1|p' "$f")
    [ -n "$v" ] || die "cannot read listen value: $f"
    printf '%s %s\n' "$f" "$v"
    case $v in
      127.0.0.1:*) ;;
      *) bad=$((bad + 1)) ;;
    esac
  done
  [ "$bad" = 0 ] || exit 1
  exit 0
fi

die 'usage: bridge-listen.sh prepare [--bin <bridge>] <dir> <config>... | bridge-listen.sh check <config>...' 64
