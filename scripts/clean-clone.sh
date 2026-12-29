#!/usr/bin/env bash
# Usage: clean-clone.sh [source_repo]
set -euo pipefail

src=${1:-$(cd "$(dirname "$0")" && git rev-parse --show-toplevel)}
git -C "$src" rev-parse --git-dir >/dev/null 2>&1 || { echo "not a git repository: $src" >&2; exit 1; }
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

modules=(
  'router|go'
  'control-ui/src|go'
  'eval|go'
  'edge-probe-rs|cargo'
  'tts-rs|cargo'
  'tts-piper|py'
  'bridge|buildsh'
)

for entry in "${modules[@]}"; do
  dir=${entry%%|*}
  kind=${entry#*|}
  if [ ! -d "$dir" ]; then
    note "module $dir absent"
    continue
  fi
  case $kind in
    go)
      if [ ! -f "$dir/go.mod" ]; then
        note "module $dir has no go.mod"
        continue
      fi
      if [ -z "$GO" ]; then
        note 'go toolchain not found'
        continue
      fi
      btargets="./..."
      if [ -d "$dir/cmd" ]; then
        btargets=". ./cmd/..."
      fi
      (cd "$dir" && GOEXPERIMENT=jsonv2 "$GO" test ./... \
        && GOEXPERIMENT=jsonv2 "$GO" vet ./... && GOEXPERIMENT=jsonv2 "$GO" build $btargets) \
        || fail "$dir tests"
      ;;
    cargo)
      if [ ! -f "$dir/Cargo.toml" ]; then
        note "module $dir has no Cargo.toml"
        continue
      fi
      if [ -z "$CARGO" ]; then
        note 'cargo not found'
        continue
      fi
      (cd "$dir" && CARGO_TARGET_DIR="$work/ct/$dir" "$CARGO" test --quiet -- --test-threads=1) || fail "$dir tests"
      ;;
    py)
      (cd "$dir" && python3 -B test_control.py) || fail "$dir tests"
      ;;
    buildsh)
      if [ ! -x "$dir/build.sh" ]; then
        note "module $dir has no build.sh"
        continue
      fi
      upstream=${QB_UPSTREAM:-https://github.com/skrashevich/quasar-bridge.git}
      if ! git ls-remote --quiet "$upstream" HEAD >/dev/null 2>&1; then
        note "$dir build: no network access to upstream"
        continue
      fi
      if [ -n "$GO" ]; then
        PATH="$(dirname "$GO"):$PATH"
      fi
      (cd "$dir" && GOTOOLCHAIN=go1.27.4 ./build.sh build-cc-stock >/dev/null) || fail "$dir build (stock)"
      (cd "$dir" && GOTOOLCHAIN=go1.27.4 QB_NEXT=1 ./build.sh build-cc-next >/dev/null) || fail "$dir build (QB_NEXT=1)"
      rm -rf "$dir/build-cc-stock" "$dir/build-cc-next"
      ;;
  esac
done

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
