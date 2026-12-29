package main

import (
	"testing"
	"time"
)

func FuzzToolsView(f *testing.F) {
	for _, raw := range []string{`{"configured":true}`, `{"configured":false}`, `{"configured":true,"pin":{"mode":"panel","code":"567","pending":true,"expires_at":42}}`, `{`, `null`} {
		f.Add([]byte(raw), int64(0))
	}
	f.Fuzz(func(t *testing.T, raw []byte, clock int64) {
		if len(raw) > toolsLimit {
			return
		}
		v, ok := readTools(raw, time.Unix(clock, 0))
		if !ok {
			return
		}
		p := v.Pin
		if p.Code != "" && (p.Mode != "panel" || !p.Pending || p.Expires == nil || *p.Expires <= clock || !toolCodeRx.MatchString(p.Code)) {
			t.Fatal("invalid or expired panel confirmation")
		}
		if len(v.MCP.Servers) > 16 {
			t.Fatal("tools summary exceeds row cap")
		}
	})
}

func FuzzBridgeJournalLine(f *testing.F) {
	for _, raw := range []string{`{"msg":"external_tts","time":"2026-01-01T00:00:00Z","route":"llm","tts":"piper","reason":"ok","chunks":2,"total_ms":80}`, `{"msg":"native_playback_status","request":"synthetic","interruption_spotted":true}`, "", "not JSON"} {
		f.Add([]byte(raw))
	}
	f.Fuzz(func(t *testing.T, raw []byte) {
		m, ok := voiceLine(raw)
		if ok && (m.Provider != "tts" || !routeKnown(m.Route) || m.Parts > 64 || m.Latency > 600000) {
			t.Fatal("invalid bridge journal metric")
		}
		id, _, playback := playbackLine(raw)
		if playback && id == "" {
			t.Fatal("untagged playback metric")
		}
	})
}
