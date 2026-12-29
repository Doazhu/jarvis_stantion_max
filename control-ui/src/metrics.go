package main

import (
	"math"
	"strconv"
	"time"
)

type series []float64

func (s series) MarshalJSON() ([]byte, error) {
	b := make([]byte, 0, 2+6*len(s))
	b = append(b, '[')
	for i, v := range s {
		if i > 0 {
			b = append(b, ',')
		}
		if math.IsNaN(v) || math.IsInf(v, 0) {
			b = append(b, "null"...)
		} else {
			b = strconv.AppendFloat(b, v, 'f', -1, 64)
		}
	}
	return append(b, ']'), nil
}
func blankSeries(n int) series {
	s := make(series, n)
	for i := range s {
		s[i] = math.NaN()
	}
	return s
}

type nodeHistory struct {
	CPU      series `json:"cpu_pct"`
	RAMUsed  series `json:"ram_used_mib"`
	RAMAvail series `json:"ram_avail_mib"`
	Temp     series `json:"temp_c"`
	Online   series `json:"online"`
}
type serviceHistory struct {
	RSS series `json:"rss_mib"`
}
type spanSeries struct {
	P50 series `json:"p50"`
	P95 series `json:"p95"`
}
type ttsHistory struct {
	Count       series     `json:"count"`
	Fallback    series     `json:"fallback"`
	FallbackPct series     `json:"fallback_pct"`
	Piper       spanSeries `json:"piper_ms"`
	Encode      spanSeries `json:"opus_encode_ms"`
	First       spanSeries `json:"first_audio_ms"`
}
type spanTotal struct {
	P50 *int `json:"p50"`
	P95 *int `json:"p95"`
}
type ttsTotal struct {
	Count       int       `json:"count"`
	Fallback    int       `json:"fallback"`
	FallbackPct *float64  `json:"fallback_pct"`
	Piper       spanTotal `json:"piper_ms"`
	Encode      spanTotal `json:"opus_encode_ms"`
	First       spanTotal `json:"first_audio_ms"`
}
type metricsSummary struct {
	TTS     ttsTotal       `json:"tts"`
	Reasons map[string]int `json:"reasons"`
}
type metricsView struct {
	Range    string                    `json:"range"`
	Step     int                       `json:"step_s"`
	Points   int                       `json:"points"`
	Start    int64                     `json:"start"`
	Now      int64                     `json:"now"`
	Nodes    map[string]nodeHistory    `json:"nodes"`
	Services map[string]serviceHistory `json:"services"`
	TTS      ttsHistory                `json:"tts"`
	Summary  metricsSummary            `json:"summary"`
	Memory   int                       `json:"memory_kib"`
}

func metricsSpan(name string) (int, int) {
	if name == "24h" {
		return 600, 144
	}
	return historyStep, 120
}
func emptyMetrics(name string, ids []string, now time.Time) metricsView {
	step, points := metricsSpan(name)
	at := now.Unix()
	s := func() series { return blankSeries(points) }
	v := metricsView{Range: name, Step: step, Points: points, Start: (at/int64(step) - int64(points) + 1) * int64(step), Now: at,
		Nodes: map[string]nodeHistory{}, Services: map[string]serviceHistory{},
		TTS: ttsHistory{s(), s(), s(), spanSeries{s(), s()}, spanSeries{s(), s()}, spanSeries{s(), s()}}, Summary: metricsSummary{Reasons: map[string]int{}}}
	for _, id := range ids {
		v.Nodes[id] = nodeHistory{s(), s(), s(), s(), s()}
	}
	for _, k := range historyServices {
		v.Services[k] = serviceHistory{s()}
	}
	return v
}
func (n *Node) nodeSet() nodeConfig {
	if d, e := n.store.read("nodes"); e == nil {
		if c, e := parseNodes(d.Full); e == nil {
			return c
		}
	}
	return defaultNodes()
}
func (n *Node) metrics(name string) Reply {
	ids := []string{}
	for _, x := range n.nodeSet().Nodes {
		ids = append(ids, x.ID)
	}
	v := emptyMetrics(name, ids, n.store.now())
	n.past.fill(&v)
	return done(v)
}
