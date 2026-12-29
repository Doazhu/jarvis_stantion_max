#!/usr/bin/env bash
set -euo pipefail
repo=$1
upstream=$2
scratch=$3
mkdir -p "$scratch"
git -C "$upstream" archive d177823da2424b76a766e774c7d8c9e769057ec2 | tar -xf - -C "$scratch"
for patch in "$repo"/bridge/patches/0[0-9][0-9][0-9]-*.patch; do
  git -C "$scratch" apply --whitespace=nowarn "$patch"
done
cp "$repo/eval/cycle-d/bridge-fuzz.go.in" "$scratch/internal/bridge/cycle_d_fuzz_test.go"
cp "$repo/eval/cycle-d/followup-fuzz.go.in" "$scratch/internal/dialogue/cycle_d_fuzz_test.go"
cp "$repo/eval/cycle-d/bridge-faults.go.in" "$scratch/internal/bridge/cycle_d_chaos_test.go"
cp "$repo/eval/cycle-d/journal-fault.go.in" "$scratch/internal/journal/cycle_d_chaos_test.go"
