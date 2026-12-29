#!/bin/sh
set -eu
cd "$(dirname "$0")"
target=${1:-aarch64-unknown-linux-musl}
case "$target" in
    aarch64-unknown-linux-musl|x86_64-unknown-linux-musl) ;;
    *) echo "Нужна цель aarch64-unknown-linux-musl или x86_64-unknown-linux-musl" >&2; exit 2 ;;
esac
cargo build --release --locked --target "$target" --config "target.$target.linker='rust-lld'"
