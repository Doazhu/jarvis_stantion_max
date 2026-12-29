package main

import (
	"encoding/json"
	"math"
	"time"
)

func sampleMetrics(name string, now time.Time) metricsView {
	v := emptyMetrics(name, []string{"station", "edge-01"}, now)
	last := v.Points - 1
	wave := func(i int, base, amp, period float64) float64 {
		return base + amp*math.Sin(2*math.Pi*float64(i)/period) + amp/3*math.Sin(2*math.Pi*float64(i)/(period/3.7))
	}
	tenth := func(x float64) float64 { return math.Round(x*10) / 10 }
	total, fails := 0, 0
	for i := range v.Points {
		if i < v.Points/6 {
			continue
		}
		s, e := v.Nodes["station"], v.Nodes["edge-01"]
		gap := i > v.Points/2 && i < v.Points/2+v.Points/20
		s.Online[i], e.Online[i] = 1, 1
		if gap {
			s.Online[i] = 0
		} else {
			s.CPU[i], s.RAMUsed[i] = tenth(wave(i, 31, 9, 40)), math.Round(wave(i, 1190, 25, 70))
			s.RAMAvail[i] = 1990 - s.RAMUsed[i]
			s.Temp[i] = tenth(wave(i, 53, 2, 90))
			v.Services["bridge"].RSS[i], v.Services["router"].RSS[i] = math.Round(wave(i, 37, 2, 60)), math.Round(wave(i, 12, 1, 50))
		}
		e.CPU[i], e.RAMUsed[i] = tenth(wave(i, 9, 4, 30)), math.Round(wave(i, 2600, 40, 80))
		e.RAMAvail[i] = 3654 - e.RAMUsed[i]
		e.Temp[i] = tenth(wave(i, 35, 1.5, 100))
		v.Services["piper"].RSS[i], v.Services["panel"].RSS[i] = math.Round(wave(i, 154, 8, 45)), math.Round(wave(i, 9, 1, 40))
		t := &v.TTS
		t.Count[i], t.Fallback[i] = 0, 0
		if gap || i%5 > 1 && i != last {
			continue
		}
		t.Count[i] = float64(1 + i%3)
		if i%35 == 0 {
			t.Fallback[i] = 1
		}
		total += int(t.Count[i])
		fails += int(t.Fallback[i])
		t.FallbackPct[i] = tenth(100 * t.Fallback[i] / t.Count[i])
		t.Piper.P50[i], t.Piper.P95[i] = math.Round(wave(i, 640, 90, 25)), math.Round(wave(i, 900, 160, 25))
		t.Encode.P50[i], t.Encode.P95[i] = math.Round(wave(i, 90, 12, 25)), math.Round(wave(i, 120, 20, 25))
		t.First.P50[i], t.First.P95[i] = math.Round(wave(i, 820, 110, 25)), math.Round(wave(i, 1100, 190, 25))
	}
	pct := tenth(100 * float64(fails) / float64(total))
	v.Summary = metricsSummary{ttsTotal{total, fails, &pct, spanTotal{new(640), new(1010)}, spanTotal{new(90), new(136)}, spanTotal{new(820), new(1240)}}, map[string]int{"ok": total - fails, "timeout": fails}}
	v.Memory = 140
	return v
}
func sampleTools(now time.Time) json.RawMessage {
	return packed(object{"configured": true, "error": "",
		"home_assistant": object{"enabled": true, "ok": true, "entities": 12, "limit": 24, "latency_ms": 18},
		"web":            object{"enabled": false},
		"notes":          object{"enabled": true, "notes": 3, "shopping": 5, "reminders": 1},
		"servers":        object{"enabled": true, "restart": []string{"tts"}},
		"sounds":         object{"enabled": false}, "briefing": object{"enabled": false},
		"mcp": object{"enabled": false, "servers": []string{}},
		"pin": object{"mode": "panel", "pending": true, "action": "restart_tts", "code": "417", "expires_at": now.Unix() + 60, "locked_until": nil}})
}
