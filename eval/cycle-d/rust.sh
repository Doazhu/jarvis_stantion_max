#!/usr/bin/env bash
set -euo pipefail
repo=$1
sha=$2
scratch=$3
cargo=$4
mkdir -p "$scratch"
git -C "$repo" archive "$sha" edge-probe-rs tts-rs | tar -xf - -C "$scratch"
awk '1' "$scratch/edge-probe-rs/src/main.rs" "$repo/eval/cycle-d/edge-frozen.rs.in" > "$scratch/edge-frozen-src"
mv "$scratch/edge-frozen-src" "$scratch/edge-probe-rs/src/main.rs"
for suite in edge tts; do
  if [ "$suite" = edge ]; then
    crate=edge-probe-rs
    file=tests/http.rs
  else
    crate=tts-rs
    file=src/api.rs
  fi
  awk '1' "$scratch/$crate/$file" "$repo/eval/cycle-d/$suite-random.rs.in" > "$scratch/$suite-random-src"
  mv "$scratch/$suite-random-src" "$scratch/$crate/$file"
done
result=0
for crate in edge-probe-rs tts-rs; do
  if ! CARGO_TARGET_DIR="$scratch/target" "$cargo" test --offline --locked --jobs 2 --manifest-path "$scratch/$crate/Cargo.toml" -- --nocapture > "$scratch/$crate-test.out" 2>&1; then
    result=1
  fi
  rg 'running [0-9]+ tests|test result|random_requests=|frozen_snapshot_recovery_ns=|^error' "$scratch/$crate-test.out" || true
  if ! CARGO_TARGET_DIR="$scratch/target" "$cargo" clippy --offline --locked --jobs 2 --all-targets --manifest-path "$scratch/$crate/Cargo.toml" > "$scratch/$crate-clippy.out" 2>&1; then
    result=1
  fi
  tail -5 "$scratch/$crate-clippy.out"
done
exit "$result"
