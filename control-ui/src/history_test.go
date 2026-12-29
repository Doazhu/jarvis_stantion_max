package main

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
	"time"
)

var historyT0 = time.Unix(1798550400, 0)

func historyView(h *history, name string, now time.Time) metricsView {
	v := emptyMetrics(name, []string{"station", "edge-01"}, now)
	h.fill(&v)
	return v
}
func same(s series, i int, want float64) bool {
	return s[i] == want || math.IsNaN(want) && math.IsNaN(s[i])
}
func TestHistoryMemory(t *testing.T) {
	h := newHistory()
	expect(t, h.bytes() <= historyLimit)
	before := h.bytes()
	h.keep([]string{"a1", "a2", "a3", "a4", "a5", "a6", "a7", "a8"})
	for i := range 3000 {
		at := historyT0.Add(time.Duration(i) * historyStep * time.Second)
		h.node(at, "a8", true, nodeMetrics{CPU: new(1.0)})
		h.speech(at, []voiceEvent{{at.Unix(), 5, 5, 5, false, "ok"}, {at.Unix(), 5, 5, 5, false, "ok"}})
	}
	expect(t, h.bytes() == before && len(h.voice) == historyVoice)
	v := historyView(h, "1h", historyT0.Add(3000*historyStep*time.Second))
	expect(t, v.Memory == (before+1023)/1024 && v.Memory <= 256)
}
func TestHistorySeries(t *testing.T) {
	nan := math.NaN()
	h := newHistory()
	h.keep([]string{"station", "edge-01"})
	at := historyT0
	for i, online := range []bool{true, true, false, true} {
		m := nodeMetrics{CPU: new(10 + float64(i)), RAMUsed: new(int64(1000 + i)), Temp: new(34.84)}
		if !online {
			m = nodeMetrics{}
		}
		h.alive(at)
		h.node(at, "station", online, m)
		h.service(at, "router", 12*1024+100)
		h.service(at, "bridge", 0)
		h.service(at, "unknown", 5)
		h.node(at, "nobody", true, m)
		at = at.Add(historyStep * time.Second)
	}
	now := at.Add(-time.Second)
	v := historyView(h, "1h", now)
	n := v.Nodes["station"]
	expect(t, v.Points == 120 && len(n.CPU) == 120 && v.Start == historyT0.Unix()-116*historyStep)
	for i, want := range []float64{nan, 10, 11, nan, 13} {
		expect(t, same(n.CPU, 115+i, want))
	}
	for i, want := range []float64{nan, 1, 1, 0, 1} {
		expect(t, same(n.Online, 115+i, want))
	}
	expect(t, n.RAMUsed[116] == 1000 && same(n.RAMAvail, 116, nan) && n.Temp[116] == 34.8)
	expect(t, v.Services["router"].RSS[119] == 12 && same(v.Services["bridge"].RSS, 119, nan) && same(v.Nodes["edge-01"].Online, 119, nan))
	expect(t, same(v.TTS.Count, 115, nan) && v.TTS.Count[116] == 0 && v.TTS.Fallback[116] == 0 && same(v.TTS.FallbackPct, 116, nan))
	d := historyView(h, "24h", now)
	x := d.Nodes["station"]
	expect(t, d.Points == 144 && len(x.CPU) == 144 && x.CPU[143] == 11.3 && x.Online[143] == 0 && same(x.CPU, 142, nan))
	later := historyView(h, "1h", now.Add(2*time.Hour))
	for i := range later.Points {
		expect(t, same(later.Nodes["station"].CPU, i, nan) && same(later.TTS.Count, i, nan))
	}
	h.keep([]string{"edge-01"})
	h.keep([]string{"edge-01", "station"})
	v = historyView(h, "1h", now)
	expect(t, same(v.Nodes["station"].CPU, 116, nan) && same(v.Nodes["station"].Online, 119, nan) && v.Services["router"].RSS[119] == 12)
}
func TestHistoryClockJump(t *testing.T) {
	h := newHistory()
	h.keep([]string{"station"})
	h.node(historyT0.Add(40*24*time.Hour), "station", true, nodeMetrics{CPU: new(99.0)})
	h.node(historyT0, "station", true, nodeMetrics{CPU: new(5.0)})
	v := historyView(h, "1h", historyT0)
	for i := range 119 {
		expect(t, math.IsNaN(v.Nodes["station"].CPU[i]))
	}
	expect(t, v.Nodes["station"].CPU[119] == 5)
}
func TestHistorySpeech(t *testing.T) {
	h := newHistory()
	h.alive(historyT0)
	list := []voiceEvent{}
	for i := 1; i <= 20; i++ {
		list = append(list, voiceEvent{historyT0.Unix(), i * 10, -1, -1, i > 18, map[bool]string{true: "timeout", false: "ok"}[i > 18]})
	}
	list = append(list, voiceEvent{historyT0.Unix() + 90, 700, 90, 820, false, "ok"}, voiceEvent{historyT0.Unix() + 9000, 710, 91, 0, false, "секрет"}, voiceEvent{At: -5, Reason: "ok"})
	now := historyT0.Add(91 * time.Second)
	h.speech(now, list)
	v := historyView(h, "1h", now)
	first := 116
	expect(t, v.TTS.Count[first] == 20 && v.TTS.Fallback[first] == 2 && v.TTS.FallbackPct[first] == 10)
	expect(t, v.TTS.Piper.P50[first] == 100 && v.TTS.Piper.P95[first] == 190 && math.IsNaN(v.TTS.Encode.P50[first]) && math.IsNaN(v.TTS.First.P95[first]))
	expect(t, math.IsNaN(v.TTS.Count[117]) && v.TTS.Count[119] == 2 && v.TTS.First.P50[119] == 820 && v.TTS.Encode.P50[119] == 90 && v.TTS.Encode.P95[119] == 91)
	s := v.Summary
	expect(t, s.TTS.Count == 22 && s.TTS.Fallback == 2 && *s.TTS.FallbackPct == 9.1 && *s.TTS.First.P50 == 820 && *s.TTS.Piper.P50 == 110)
	expect(t, len(s.Reasons) == 3 && s.Reasons["ok"] == 19 && s.Reasons["timeout"] == 2 && s.Reasons["other"] == 1)
	b, e := json.Marshal(v)
	mustOK(t, e)
	expect(t, !strings.Contains(string(b), "секрет") && !strings.Contains(string(b), "NaN") && json.Valid(b))
	empty := historyView(newHistory(), "24h", now)
	expect(t, empty.Summary.TTS.FallbackPct == nil && empty.Summary.TTS.Piper.P50 == nil && len(empty.Summary.Reasons) == 0)
}
func TestHistoryOverflow(t *testing.T) {
	h := newHistory()
	now := historyT0
	for i := range historyVoice + 10 {
		now = historyT0.Add(time.Duration(i/2048) * historyStep * time.Second)
		h.alive(now)
		h.speech(now, []voiceEvent{{now.Unix(), 5, 5, 5, false, "ok"}})
	}
	v := historyView(h, "1h", now)
	expect(t, math.IsNaN(v.TTS.Count[117]) && v.TTS.Count[118] == 2048 && v.TTS.Count[119] == 10)
}
func TestHistoryClock(t *testing.T) {
	lag := 1500 * time.Millisecond
	for shift, want := range map[time.Duration]time.Duration{0: lag, lag: 30 * time.Second, 10 * time.Second: 20*time.Second + lag, 31 * time.Second: 500 * time.Millisecond} {
		expect(t, untilNext(historyT0.Add(shift), lag) == want)
	}
}
