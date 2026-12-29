package main

import (
	"bytes"
	"encoding/json"
	"slices"
	"sort"
	"strings"
	"time"
)

type Metric struct {
	Time      int64  `json:"at"`
	Provider  string `json:"provider"`
	Route     string `json:"route"`
	Rule      string `json:"rule,omitempty"`
	Latency   int    `json:"ms"`
	HTTP      int    `json:"http,omitempty"`
	Prefill   int    `json:"in,omitempty"`
	Output    int    `json:"out,omitempty"`
	Length    int    `json:"length,omitempty"`
	Match     bool   `json:"matched"`
	Fallback  bool   `json:"fallback"`
	Moderated bool   `json:"moderated"`
	Calls     int    `json:"calls"`
	TTS       string `json:"tts,omitempty"`
	Reason    string `json:"reason,omitempty"`
	Parts     int    `json:"chunks,omitempty"`
	End       string `json:"end,omitempty"`
	First     *int   `json:"first_audio_ms,omitempty"`
	Gaps      *int   `json:"underruns,omitempty"`
	Played    *int   `json:"played_ms,omitempty"`
	playback
	tag string
}
type playback struct {
	Broken *bool `json:"interruption_spotted,omitempty"`
	Lead   *int  `json:"player_start_after_first_chunk,omitempty"`
	Lag    *int  `json:"player_start_after_last_chunk,omitempty"`
}
type period struct {
	Responses int `json:"responses"`
	Calls     int `json:"calls"`
	In        int `json:"in"`
	Out       int `json:"out"`
	MS        int `json:"ms"`
	Moderated int `json:"moderated"`
	Fallback  int `json:"fallback"`
}

var msk = time.FixedZone("MSK", 3*3600)

func routeKnown(v string) bool {
	switch v {
	case "primary", "think", "local_exec", "local_macro", "local_reply", "llm", "yandex":
		return true
	}
	return false
}
func routerLine(line []byte) (Metric, bool) {
	var m Metric
	if len(line) < 29 || len(line) > 1024 || !bytes.Contains(line, []byte("route=")) {
		return m, false
	}
	t, e := time.ParseInLocation("2006/01/02 15:04:05", string(line[:19]), time.UTC)
	if e != nil {
		return m, false
	}
	m.Time = t.Unix()
	for _, p := range strings.Fields(string(line[19:])) {
		key, val, has := strings.Cut(p, "=")
		if !has {
			continue
		}
		switch key {
		case "route":
			if routeKnown(val) {
				m.Route = val
			}
		case "provider":
			switch val {
			case "gigachat", "polza", "none":
				m.Provider = val
			}
		case "http_status":
			m.HTTP = num(val)
		case "latency_ms":
			m.Latency = num(val)
		case "answer_chars":
			m.Length = num(val)
		case "prompt_tokens":
			m.Prefill = num(val)
		case "completion_tokens":
			m.Output = num(val)
		case "api_calls":
			m.Calls = num(val)
		case "profanity_matched":
			m.Match = val == "true"
		case "profanity_fallback":
			m.Fallback = val == "true"
		case "issue":
			m.Moderated = val == "moderation"
		}
	}
	m.Moderated = m.Moderated || m.Fallback
	return m, m.Route != "" && m.Provider != "" && m.Calls >= 0 && m.Calls <= 2 && m.HTTP <= 599 && m.Latency >= 0 && m.Latency < 120000 && m.Length >= 0 && m.Length < 1000000
}

var voiceReasons = []string{"other", "ok", "directives", "empty_text", "rule_excluded", "intent_excluded", "markup", "multiple_or_streaming", "timeout", "substream", "text_limit", "connection_refused", "busy", "format", "incomplete", "content_type", "http_429", "http_500", "http_504", "http_401", "duration_limit", "buffer_limit", "disabled", "codec_error", "invalid_wav_or_codec", "sdk_write", "interleaved", "late_speak", "empty_audio", "transport", "framing", "token_file", "length", "request", "empty", "empty_packet", "empty_stream", "invalid_opus", "raw_nonjson", "stream_control", "after_close"}

func reasonIndex(s string) int { return max(0, slices.Index(voiceReasons, s)) }
func voiceLine(line []byte) (Metric, bool) {
	if len(line) > 2400 || !bytes.Contains(line, []byte(`"msg":"external_tts"`)) {
		return Metric{}, false
	}
	var v struct {
		Time                     time.Time
		Route, Rule, TTS, Reason string
		Latency                  float64 `json:"total_ms"`
		Chunks                   int
		Request, End             string
		First                    *float64 `json:"first_audio_ms"`
		Gaps                     *float64 `json:"underruns"`
		Played                   *float64 `json:"played_ms"`
	}
	if json.Unmarshal(line, &v) != nil || v.Time.IsZero() || v.Route != "llm" && v.Route != "yandex" || v.Chunks > 64 || v.Latency > 600000 {
		return Metric{}, false
	}
	switch v.TTS {
	case "piper", "yandex_fallback", "alice_original":
	default:
		return Metric{}, false
	}
	v.Reason = voiceReasons[reasonIndex(v.Reason)]
	switch v.End {
	case "complete", "cancelled", "cut", "fallback":
	default:
		v.End = ""
	}
	rule := ""
	for _, name := range permittedRules {
		if name == v.Rule {
			rule = name
		}
	}
	return Metric{Time: v.Time.Unix(), Provider: "tts", Route: v.Route, Rule: rule, Latency: int(v.Latency), TTS: v.TTS, Reason: v.Reason, Parts: v.Chunks,
		End: v.End, First: within(v.First, 0), Gaps: within(v.Gaps, 0), Played: within(v.Played, 0), tag: v.Request}, true
}
func within(v *float64, low float64) *int {
	if v == nil || *v < low || *v > 3600000 {
		return nil
	}
	n := int(*v)
	return &n
}
func playbackLine(line []byte) (string, playback, bool) {
	var v struct {
		Request string
		Broken  *bool    `json:"interruption_spotted"`
		Lead    *float64 `json:"player_start_after_first_chunk"`
		Lag     *float64 `json:"player_start_after_last_chunk"`
	}
	if len(line) > 2400 || !bytes.Contains(line, []byte(`"msg":"native_playback_status"`)) || json.Unmarshal(line, &v) != nil || v.Request == "" {
		return "", playback{}, false
	}
	return v.Request, playback{v.Broken, within(v.Lead, -3600000), within(v.Lag, -3600000)}, true
}
func (p playback) join(q playback) playback {
	if q.Broken != nil && (p.Broken == nil || *q.Broken) {
		p.Broken = q.Broken
	}
	if q.Lead != nil {
		p.Lead = q.Lead
	}
	if q.Lag != nil {
		p.Lag = q.Lag
	}
	return p
}
func countPeriods(now time.Time) [3]int64 {
	x := now.In(msk)
	day := time.Date(x.Year(), x.Month(), x.Day(), 0, 0, 0, 0, msk)
	return [3]int64{day.Unix(), day.AddDate(0, 0, -(int(day.Weekday())+6)%7).Unix(), time.Date(x.Year(), x.Month(), 1, 0, 0, 0, 0, msk).Unix()}
}
func (n *Node) journal(op string) Reply {
	starts := countPeriods(time.Now())
	list := make([]Metric, 0, 200)
	oldest := int64(0)
	httpStatus := map[string]int{}
	// Provider totals use only the rotating, structured router log. A fallback
	// can include usage from both models; its combined total is shown separately.
	count := map[string]*[3]period{"all": {}, "gigachat": {}, "polza": {}, "combined": {}}
	for _, ext := range []string{".previous", ""} {
		tailLines(jarDir+"/router.log"+ext, 1<<20, func(b []byte) {
			m, ok := routerLine(b)
			if !ok {
				return
			}
			if oldest == 0 || m.Time < oldest {
				oldest = m.Time
			}
			if op == "events" {
				list = append(list, m)
				if len(list) > 200 {
					copy(list, list[len(list)-110:])
					list = list[:110]
				}
			}
			if m.Provider == "none" {
				return
			}
			httpStatus[m.Provider] = m.HTTP
			k := m.Provider
			if m.Fallback {
				k = "combined"
			}
			for i, s := range starts {
				if m.Time < s {
					continue
				}
				for _, group := range []string{"all", k} {
					p := &count[group][i]
					p.Responses++
					p.Calls += m.Calls
					p.MS += m.Latency
					p.In += m.Prefill
					p.Out += m.Output
					if m.Moderated {
						p.Moderated++
					}
					if m.Fallback {
						p.Fallback++
					}
				}
			}
		})
	}
	if op == "budget" {
		return done(object{"periods": count, "first": oldest, "start": starts, "status": httpStatus})
	}
	voice := make([]Metric, 0, 100)
	total, fb, local, original := 0, 0, 0, 0
	heard := map[string]playback{}
	tailBridge(1<<20, func(b []byte) {
		if tag, p, ok := playbackLine(b); ok {
			heard[tag] = heard[tag].join(p)
			return
		}
		m, ok := voiceLine(b)
		if !ok {
			return
		}
		switch m.TTS {
		case "yandex_fallback":
			fb++
			total++
		case "piper":
			local++
			total++
		case "alice_original":
			original++
			if m.Parts > 0 || m.Reason == "timeout" {
				fb++
				total++
			}
		}
		voice = append(voice, m)
		if len(voice) > 160 {
			copy(voice, voice[len(voice)-90:])
			voice = voice[:90]
		}
	})
	for i := range voice {
		voice[i].playback = heard[voice[i].tag]
	}
	list = append(list, voice...)
	sort.SliceStable(list, func(i, j int) bool { return list[i].Time > list[j].Time })
	return done(object{"events": list[:min(len(list), 96)], "failures": fb, "count": total, "local": local, "original": original})
}
