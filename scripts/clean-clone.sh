#!/usr/bin/env bash
# Fresh clone from the local repository, then tests, secret scan and artifact check.
# Run it after the branches are merged. Usage: clean-clone.sh [source_repo]
set -euo pipefail

src=${1:-$(cd "$(dirname "$0")" && git rev-parse --show-toplevel)}
[ -d "$src/.git" ] || { echo "not a git repository: $src" >&2; exit 1; }
branch=$(git -C "$src" rev-parse --abbrev-ref HEAD)
rev=$(git -C "$src" rev-parse --short HEAD)

GO=$( [ -x "$HOME/go/pkg/mod/golang.org/toolchain@v0.0.1-go1.27.5.darwin-arm64/bin/go" ] \
  && printf '%s' "$HOME/go/pkg/mod/golang.org/toolchain@v0.0.1-go1.27.5.darwin-arm64/bin/go" \
  || command -v go ) || true
CARGO=""
if [ -x "$HOME/Perplexity/tools/rust/cargo/bin/cargo" ]; then
  CARGO=$HOME/Perplexity/tools/rust/cargo/bin/cargo
  export RUSTUP_HOME=$HOME/Perplexity/tools/rust/rustup
  export CARGO_HOME=$HOME/Perplexity/tools/rust/cargo
fi

work=$(mktemp -d "${TMPDIR:-/tmp}/clean-clone.XXXXXX")
keep=0
fail() { echo "FAIL: $1" >&2; keep=1; }
note() { echo "SKIP: $1" >&2; }

git clone --quiet --no-hardlinks "$src" "$work/repo"
printf 'clone branch=%s rev=%s\n' "$branch" "$rev"

cd "$work/repo"

python3 scripts/scan.py . || fail 'secret scan'
out=$(python3 scripts/scan.py . 2>/dev/null | tail -1)
printf 'scan %s\n' "$out"

if [ -n "$GO" ]; then
  (cd router && GOEXPERIMENT=jsonv2 "$GO" test ./... && "$GO" vet ./... && GOEXPERIMENT=jsonv2 "$GO" build ./...) \
    || fail 'router tests'
  (cd control-ui/src && GOEXPERIMENT=jsonv2 "$GO" test ./... && GOEXPERIMENT=jsonv2 "$GO" build ./...) \
    || fail 'control-ui tests'
else
  note 'go toolchain not found'
fi

if [ -n "$CARGO" ]; then
  (cd edge-probe-rs && "$CARGO" test --quiet) || fail 'edge-probe-rs tests'
else
  note 'cargo not found'
fi

(cd tts-piper && python3 -B test_control.py) || fail 'tts-piper tests'

if [ -x bridge/build.sh ]; then
  (cd bridge && ./build.sh >/dev/null) || note 'bridge build (network or toolchain)'
fi

bad=$(find . -path ./.git -prune -o -type f \( \
  -name '*.onnx' -o -name '*.jar' -o -name '*.apk' -o -name '*.so' \
  -o -name '*.zip' -o -name '*.tar' -o -name '*.tar.gz' -o -name '*.tgz' \
  -o -name '*.gz' -o -name '*.whl' -o -name '*.wav' -o -name '*.bin' \) -print)
if [ -n "$bad" ]; then
  printf '%s\n' "$bad"
  fail 'forbidden artifacts found'
else
  echo 'artifacts=clean'
fi
printf 'files=%s\n' "$(find . -path ./.git -prune -o -type f -print | wc -l | tr -d ' ')"

if [ "$keep" = 0 ]; then
  rm -rf "$work"
  echo 'clean-clone: PASS'
else
  echo "clean-clone: FAIL, kept $work/repo" >&2
  exit 1
fi
