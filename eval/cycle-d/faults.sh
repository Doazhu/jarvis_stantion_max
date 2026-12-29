#!/usr/bin/env bash
set -euo pipefail
repo=$1
bridge=$2
scratch=$3
go=$4
bridge_go=$5
mkdir -p "$scratch"
export GOMAXPROCS=2 TMPDIR="$scratch" GOTMPDIR="$scratch"
check() {
  local module=$1 bin=$2 experiment=$3 pattern=$4 pkg=$5 label=$6
  GOEXPERIMENT=$experiment "$bin" -C "$module" test -p 2 -count=1 -v -timeout 2m -run "$pattern" "$pkg" | tee "$scratch/$label.out"
}
check "$repo/router" "$go" jsonv2 '^TestCycleDRouterProcessRestart$' . router
check "$repo/router" "$go" jsonv2 '^TestCycleDNotesPageLimit$' ./internal/notes notes
check "$repo/control-ui/src" "$go" jsonv2 '^TestCycleD(ProbeRecovery|ClockRollback)$' . panel
check "$bridge" "$bridge_go" '' '^Test(CycleD(PiperRecovery|RouterTransportRestart)|SentenceStreamCancel|Cancel(ReachesReplyWhileWriteBlocks|LetsStartedFrameFinish|ReachesRequestWhileUpstreamBlocks)|ChaosSDKDisconnectAfter200ms)$' ./internal/bridge bridge
check "$bridge" "$bridge_go" '' '^TestCycleDJournalWriteLimit$' ./internal/journal journal
check "$bridge" "$bridge_go" '' '^TestServerSIGHUPReload$' ./cmd/quasar-bridge reload
