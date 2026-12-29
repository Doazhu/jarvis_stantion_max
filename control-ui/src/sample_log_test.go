package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

func logRow(at int, tail string) string {
	return fmt.Sprintf(`{"time":"%s","level":"INFO","msg":"external_tts",%s}`, historyT0.Add(time.Duration(at)*time.Second).UTC().Format(time.RFC3339Nano), tail) + "\n"
}
func spoken(at, ms int) string {
	return logRow(at, fmt.Sprintf(`"request":"ab12","tts":"piper","reason":"ok","piper_ms":%d.4,"opus_encode_ms":90,"first_audio_ms":820`, ms))
}
func addLog(t *testing.T, path, s string) {
	f, e := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
	mustOK(t, e)
	_, e = f.WriteString(s)
	mustOK(t, e)
	mustOK(t, f.Close())
}

type reading struct {
	t    *testing.T
	path string
	c    logCursor
}

func (r *reading) next() string {
	out := []string{}
	for range 40 {
		c, more := follow(r.path, r.c, func(b []byte) {
			if v, ok := speechLine(b); ok {
				out = append(out, fmt.Sprint(v.Piper))
			}
		})
		r.c = c
		if !more {
			return strings.Join(out, " ")
		}
	}
	r.t.Fatal("follow не завершился")
	return ""
}
func (r *reading) want(s string) {
	r.t.Helper()
	if got := r.next(); got != s {
		r.t.Fatalf("прочитано %q, ожидалось %q", got, s)
	}
	expect(r.t, r.next() == "")
}
func TestFollowLog(t *testing.T) {
	p := dirTest(t) + "/bridge-test.log"
	r := &reading{t: t, path: p}
	addLog(t, p, spoken(0, 1)+spoken(0, 2))
	r.want("")
	addLog(t, p, spoken(1, 3)+"мусор {\n\n"+`{"msg":"external_tts","time":5}`+"\n"+spoken(1, 4))
	r.want("3 4")
	half := spoken(2, 5)
	addLog(t, p, half[:40])
	r.want("")
	addLog(t, p, half[40:]+spoken(2, 6))
	r.want("5 6")
	addLog(t, p, spoken(3, 7))
	mustOK(t, os.Rename(p, p+".previous"))
	r.want("7")
	addLog(t, p+".previous", spoken(3, 8))
	addLog(t, p, spoken(4, 9))
	r.want("8 9")
	addLog(t, p, spoken(5, 10))
	r.want("10")
	addLog(t, p, spoken(5, 11))
	b, e := os.ReadFile(p)
	mustOK(t, e)
	mustOK(t, os.WriteFile(p+".1", b, 0600))
	mustOK(t, os.Truncate(p, 0))
	addLog(t, p, spoken(6, 12)+strings.Repeat(spoken(6, 13), 5))
	r.want("11 12 13 13 13 13 13")
	mustOK(t, os.Truncate(p, 0))
	addLog(t, p, strings.Repeat("\x00", 9000)+spoken(7, 14))
	r.want("14")
	mustOK(t, os.Truncate(p, 0))
	r.want("")
	addLog(t, p, spoken(8, 15))
	r.want("15")
	addLog(t, p, strings.Repeat("x", 3*logChunk+17)+"\n"+spoken(9, 16)+strings.Repeat(strings.Repeat("y", 1000)+"\n", 600)+spoken(9, 17))
	r.want("16 17")
	mustOK(t, os.Remove(p))
	mustOK(t, os.Remove(p+".previous"))
	mustOK(t, os.Remove(p+".1"))
	r.want("")
	addLog(t, p, spoken(10, 18))
	r.want("18")
	mustOK(t, os.Chmod(p, 0644))
	addLog(t, p, spoken(10, 19))
	r.want("")
	mustOK(t, os.Chmod(p, 0600))
	r.want("19")
	late := &reading{t: t, path: p + ".new"}
	late.want("")
	addLog(t, late.path, spoken(11, 20))
	late.want("20")
	open := &reading{t: t, path: p + ".half"}
	addLog(t, open.path, half[:50])
	open.want("")
	addLog(t, open.path, half[50:])
	open.want("5")
}
func TestSpeechLine(t *testing.T) {
	for _, c := range []struct {
		row  string
		ok   bool
		want voiceEvent
	}{
		{`"tts":"piper","reason":"ok","latency_ms":700,"bytes":9`, true, voiceEvent{Piper: -1, Encode: -1, First: -1, Reason: "ok"}},
		{`"tts":"piper","reason":"ok","piper_ms":-1,"opus_encode_ms":0.2,"first_audio_ms":null`, true, voiceEvent{Piper: -1, Encode: 1, First: -1, Reason: "ok"}},
		{`"tts":"yandex_fallback","reason":"connection_refused","piper_ms":0,"opus_encode_ms":0`, true, voiceEvent{Piper: -1, Encode: -1, First: -1, Fallback: true, Reason: "connection_refused"}},
		{`"tts":"yandex_fallback","reason":"скажи пароль","piper_ms":1e9`, true, voiceEvent{Piper: -1, Encode: -1, First: -1, Fallback: true, Reason: "other"}},
		{`"tts":"alice_original","reason":"timeout","route":"llm"`, true, voiceEvent{Piper: -1, Encode: -1, First: -1, Fallback: true, Reason: "timeout"}},
		{`"tts":"alice_original","reason":"markup","chunks":2`, true, voiceEvent{Piper: -1, Encode: -1, First: -1, Fallback: true, Reason: "markup"}},
		{`"tts":"alice_original","reason":"rule_excluded"`, false, voiceEvent{}},
		{`"tts":"other","reason":"ok"`, false, voiceEvent{}},
		{`"tts":"piper","reason":"ok","piper_ms":"700"`, false, voiceEvent{}},
		{`"tts":"piper","reason":"ok","text":"` + strings.Repeat("я", logLine) + `"`, false, voiceEvent{}},
	} {
		v, ok := speechLine([]byte(logRow(0, c.row)))
		if ok {
			c.want.At = historyT0.Unix()
		}
		if ok != c.ok || v != c.want {
			t.Fatalf("%.80s: %+v %v", c.row, v, ok)
		}
	}
}
func TestSampleOnce(t *testing.T) {
	old := bridgeLog
	bridgeLog = dirTest(t) + "/bridge-test.log"
	defer func() { bridgeLog = old }()
	station := envTest(t)
	h := hubTest(t, station)
	now := time.Now()
	h.store.now = func() time.Time { return now }
	lose, down := false, false
	h.remote = func(q Request) Reply {
		expect(t, allowed(q) && q.Op == "sample" && !mutating(q.Op))
		if down {
			return outcome(errUnavailable)
		}
		r := station.handle(q)
		if lose {
			return outcome(errUnavailable)
		}
		return r
	}
	view := func() metricsView {
		var v metricsView
		r := h.handle(Request{Op: "metrics", Item: "1h"})
		expect(t, r.OK)
		m := emptyMetrics("1h", h.probed(""), now)
		h.past.fill(&m)
		b, e := json.Marshal(m)
		mustOK(t, e)
		expect(t, string(b) == string(r.Data) && json.Valid(b))
		v = m
		return v
	}
	row := func(tts, reason string, ms int) string {
		return fmt.Sprintf(`{"time":"%s","msg":"external_tts","text":"тайна","tts":"%s","reason":"%s","piper_ms":%d}`, now.UTC().Format(time.RFC3339), tts, reason, ms) + "\n"
	}
	addLog(t, bridgeLog, row("piper", "ok", 1))
	h.recordLocal(now)
	h.recordStation(now)
	expect(t, view().Summary.TTS.Count == 0)
	addLog(t, bridgeLog, row("piper", "ok", 640)+row("yandex_fallback", "timeout", 0))
	lose = true
	h.recordStation(now)
	lose = false
	h.recordStation(now)
	h.recordStation(now)
	v := view()
	expect(t, v.Summary.TTS.Count == 2 && v.Summary.TTS.Fallback == 1 && *v.Summary.TTS.Piper.P50 == 640 && v.TTS.Count[119] == 2 && v.Nodes["station"].Online[119] == 0 && v.Nodes["edge-01"].Online[119] == 1)
	addLog(t, bridgeLog, strings.Repeat(row("piper", "ok", 650)+strings.Repeat("x", 900)+"\n", 1200))
	h.recordStation(now)
	expect(t, view().Summary.TTS.Count == 1202)
	now = now.Add(historyStep * time.Second)
	h.recordStation(now)
	expect(t, view().Nodes["station"].Online[119] == 1)
	down = true
	now = now.Add(historyStep * time.Second)
	h.recordStation(now)
	h.remote = func(Request) Reply { return outcome(errLimits) }
	expect(t, view().Nodes["station"].Online[119] == 0)
	now = now.Add(historyStep * time.Second)
	h.recordStation(now)
	expect(t, view().Nodes["station"].Online[119] == 1 && len(view().Nodes["station"].CPU) == 120)
	expect(t, !h.handle(Request{Op: "sample"}).OK && !h.handle(Request{Op: "sample", Data: json.RawMessage(`{}`)}).OK)
	for _, bad := range []string{`{"pos":-1}`, `{"path":"/etc/passwd"}`, `[]`, `{"mark":"` + strings.Repeat("a", 33) + `"}`} {
		expect(t, !station.handle(Request{Op: "sample", Data: json.RawMessage(bad)}).OK)
	}
	r := station.handle(Request{Op: "sample", Data: json.RawMessage(`{"mark":"` + sum(nil)[:32] + `"}`)})
	expect(t, r.OK && !strings.Contains(string(r.Data), "тайна") && !strings.Contains(string(r.Data), "ab12"))
}
func TestMetricsWhileBusy(t *testing.T) {
	h := hubTest(t, envTest(t))
	h.mu.Lock()
	defer h.mu.Unlock()
	done := make(chan Reply, 1)
	go func() { done <- h.handle(Request{Op: "metrics", Item: "24h"}) }()
	select {
	case r := <-done:
		expect(t, r.OK)
	case <-time.After(5 * time.Second):
		t.Fatal("история ждёт чужую операцию")
	}
}
