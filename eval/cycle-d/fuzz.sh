#!/usr/bin/env bash
set -euo pipefail
repo=$1
bridge=$2
scratch=$3
go=$4
bridge_go=$5
mkdir -p "$scratch"
failed=0
fuzz() {
  local module=$1 bin=$2 experiment=$3 pkg=$4 target=$5
  if ! GOMAXPROCS=2 GOEXPERIMENT=$experiment "$bin" -C "$module" test -p 2 -parallel 1 -run '^$' -fuzz "^$target$" -fuzztime 45s -fuzzminimizetime 300ms "$pkg" > "$scratch/$target.out" 2>&1; then
    failed=1
  fi
  printf '%s: ' "$target"
  awk '/fuzz: elapsed:/ {line=$0} /^PASS|^FAIL/ {status=$1} END {print status, line}' "$scratch/$target.out"
}
for target in FuzzValidateWebURL FuzzExtractHTML FuzzReminderPhrase FuzzToolsConfig FuzzSpokenPIN; do
  fuzz "$repo/router" "$go" jsonv2 ./internal/tools "$target"
done
for target in FuzzPanelBitmap25x16 FuzzTicker FuzzNodeAddress FuzzToolsView FuzzBridgeJournalLine; do
  fuzz "$repo/control-ui/src" "$go" jsonv2 . "$target"
done
fuzz "$repo/eval" "$go" jsonv2 . FuzzCorpusRow
for target in FuzzSentenceSegments FuzzSpeechSegments FuzzRoutingPreview FuzzReplaceYandexTTSDirectives FuzzWAVHeader FuzzOggOpusPages FuzzOpusTOC; do
  fuzz "$bridge" "$bridge_go" '' ./internal/bridge "$target"
done
fuzz "$bridge" "$bridge_go" '' ./internal/dialogue FuzzFollowupReplay
exit "$failed"
