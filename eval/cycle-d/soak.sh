#!/usr/bin/env bash
set -euo pipefail
repo=$1
bridge=$2
scratch=$3
go=$4
bridge_go=$5
mkdir -p "$scratch"
for suite in router panel bridge; do
  case "$suite" in
    router) module="$repo/router"; pkg=internal/tools; kind=tools; bin=$go; experiment=jsonv2 ;;
    panel) module="$repo/control-ui/src"; pkg=.; kind=main; bin=$go; experiment=jsonv2 ;;
    bridge) module=$bridge; pkg=internal/bridge; kind=bridge; bin=$bridge_go; experiment= ;;
  esac
  sed "1s/stub/$kind/" "$repo/eval/cycle-d/soak-common.go.in" > "$scratch/$suite-common.go"
  cp "$repo/eval/cycle-d/soak-$suite.go.in" "$scratch/$suite-work.go"
  node -e 'const [a,b,c,d]=process.argv.slice(1); console.log(JSON.stringify({Replace:{[a]:b,[c]:d}}))' \
    "$module/$pkg/cycle_d_common_test.go" "$scratch/$suite-common.go" \
    "$module/$pkg/cycle_d_work_test.go" "$scratch/$suite-work.go" > "$scratch/$suite-overlay.json"
  GOMAXPROCS=2 GOEXPERIMENT=$experiment "$bin" -C "$module" test -overlay "$scratch/$suite-overlay.json" -p 3 -c -o "$scratch/$suite.test" "./$pkg"
done
export GOMAXPROCS=2 CYCLE_D_SOAK=${CYCLE_D_SOAK:-10m}
pids=()
for suite in router panel bridge; do
  "$scratch/$suite.test" -test.run '^TestCycleDSoak$' -test.v -test.timeout 15m > "$scratch/$suite.out" 2>&1 &
  pids+=("$!")
done
result=0
for pid in "${pids[@]}"; do
  wait "$pid" || result=1
done
for suite in router panel bridge; do
  printf '%s\n' "$suite"
  tail -8 "$scratch/$suite.out"
done
exit "$result"
