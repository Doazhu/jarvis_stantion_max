#!/usr/bin/env bash
# Template: atomically replaces one file on the station and keeps a verified backup. Restarts nothing.
# Usage: deploy-file.sh <local file> <absolute remote path> <mode>
set -euo pipefail
: "${JARVIS_STATION:?root@адрес Станции}"
src=$1 dst=$2 mode=$3
[[ $dst =~ ^/data/[A-Za-z0-9._/-]+$ && $dst != *..* && $mode =~ ^0?[0-7]{3}$ ]] || { echo 'bad arguments' >&2; exit 1; }
new=$(shasum -a 256 "$src" | cut -d' ' -f1)
run=(ssh -T -o BatchMode=yes -o StrictHostKeyChecking=yes -p 2222 "$JARVIS_STATION")
tmp=$("${run[@]}" "umask 077; mktemp '$dst.XXXXXX'")
"${run[@]}" "cat > '$tmp'" < "$src"
"${run[@]}" /system/bin/sh <<EOS
set -eu
umask 077
[ "\$(sha256sum '$tmp' | cut -c1-64)" = $new ] || { rm -f '$tmp'; echo 'transfer mismatch'; exit 1; }
b=\$(mktemp -d /data/local/jarvis-backup.XXXXXX)
if [ -e '$dst' ]; then
  cp -p '$dst' "\$b/original"
  (cd "\$b" && sha256sum original > SHA256SUMS)
  stat -c '%u:%g %a %n' '$dst' > "\$b/metadata"
fi
chown 0:0 '$tmp'
chmod $mode '$tmp'
mv -f '$tmp' '$dst'
echo "installed=$new backup=\$b"
EOS
