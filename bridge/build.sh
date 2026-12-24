#!/usr/bin/env bash
# Rebuilds the ARM64 bridge from the pinned upstream commit and the patches in this folder.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
work=${1:-"$here/build"}
base=d177823da2424b76a766e774c7d8c9e769057ec2
want=ed5341350f45cdac32ed38d13ba148ad73789ffcc3e4558d3e8cdf55cd2af243
upstream=${QB_UPSTREAM:-https://github.com/skrashevich/quasar-bridge.git}

[ ! -e "$work" ] || { echo "Каталог уже есть: $work" >&2; exit 1; }
go version | grep -q 'go1\.27\.4 ' || echo "Внимание: эталон собран Go 1.27.4, сумма может отличаться" >&2
mkdir -p "$work"
git clone --quiet --no-checkout "$upstream" "$work/src"
git -C "$work/src" checkout --quiet --detach "$base"
for p in "$here"/patches/000*.patch; do
  git -C "$work/src" apply --whitespace=nowarn "$p"
  echo "applied $(basename "$p")"
done
[ "${QB_TEST:-0}" = 0 ] || (cd "$work/src" && go test ./...)
cd "$work/src"
GOOS=linux GOARCH=arm64 GOARM64=v8.0 CGO_ENABLED=0 GOEXPERIMENT= GOFLAGS= \
  go build -mod=readonly -trimpath -buildvcs=false -ldflags='-s -w' -o "$work/quasar-bridge" ./cmd/quasar-bridge
got=$(shasum -a 256 "$work/quasar-bridge" | cut -d' ' -f1)
echo "sha256 $got"
if [ "$got" = "$want" ]; then echo "Совпадает с установленным мостом"; else echo "Отличается от эталона $want" >&2; exit 2; fi
