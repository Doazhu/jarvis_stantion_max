package main

import (
	"cmp"
	"context"
	"encoding/json"
	"math"
	"os"
	"slices"
	"sync"
	"time"
	"unsafe"
)

const (
	historyStep   = 30
	historyNodes  = 8
	historyFields = 5
	historyVoice  = 4096
	historyLimit  = 256 << 10
)

var historyServices = []string{"piper", "bridge", "router", "panel"}

type historyRing struct {
	step int64
	at   []int64
	mean []float32
	n    []uint8
}
type voicePoint struct {
	at                   uint32
	piper, encode, first int32
	fallback             bool
	reason               uint8
}
type history struct {
	mu    sync.Mutex
	rings []historyRing
	nodes [historyNodes]string
	voice []voicePoint
	next  int
	lost  int64
}

func newHistory() *history {
	h := &history{voice: make([]voicePoint, 0, historyVoice)}
	width := len(historyServices) + historyNodes*historyFields
	for _, name := range []string{"1h", "24h"} {
		step, points := metricsSpan(name)
		h.rings = append(h.rings, historyRing{int64(step), make([]int64, points), make([]float32, points*width), make([]uint8, points*width)})
	}
	return h
}
func (h *history) bytes() int {
	n := int(unsafe.Sizeof(*h)) + cap(h.voice)*int(unsafe.Sizeof(voicePoint{})) + cap(h.rings)*int(unsafe.Sizeof(historyRing{}))
	for _, r := range h.rings {
		n += cap(r.at)*8 + cap(r.mean)*4 + cap(r.n)
	}
	return n
}
func (r *historyRing) width() int { return len(r.n) / len(r.at) }
func (r *historyRing) open(slot int64) int {
	i := int(slot % int64(len(r.at)))
	if r.at[i] != slot {
		w := r.width()
		clear(r.n[i*w : (i+1)*w])
		r.at[i] = slot
	}
	return i
}
func (r *historyRing) put(at time.Time, col int, v float64, least bool) {
	k := r.open(at.Unix()/r.step)*r.width() + col
	switch {
	case r.n[k] == 0:
		r.mean[k] = float32(v)
	case least:
		r.mean[k] = min(r.mean[k], float32(v))
	default:
		r.mean[k] += (float32(v) - r.mean[k]) / float32(min(int(r.n[k])+1, math.MaxUint8))
	}
	if r.n[k] < math.MaxUint8 {
		r.n[k]++
	}
}
func (r *historyRing) get(slot int64, col int) (float64, bool) {
	i := int(slot % int64(len(r.at)))
	k := i*r.width() + col
	return float64(r.mean[k]), r.at[i] == slot && r.n[k] > 0
}
func (h *history) put(at time.Time, col int, v float64, least bool) {
	for i := range h.rings {
		h.rings[i].put(at, col, v, least)
	}
}
func (h *history) alive(at time.Time) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for i := range h.rings {
		h.rings[i].open(at.Unix() / h.rings[i].step)
	}
}
func (h *history) column(id string) int {
	i := slices.Index(h.nodes[:], id)
	if i < 0 {
		return -1
	}
	return len(historyServices) + i*historyFields
}
func (h *history) keep(ids []string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for i, id := range h.nodes {
		if id == "" || slices.Contains(ids, id) {
			continue
		}
		h.nodes[i] = ""
		first := len(historyServices) + i*historyFields
		for _, r := range h.rings {
			for p := range r.at {
				clear(r.n[p*r.width()+first : p*r.width()+first+historyFields])
			}
		}
	}
	for _, id := range ids {
		if i := slices.Index(h.nodes[:], ""); i >= 0 && !slices.Contains(h.nodes[:], id) {
			h.nodes[i] = id
		}
	}
}
func (h *history) node(at time.Time, id string, online bool, m nodeMetrics) {
	h.mu.Lock()
	defer h.mu.Unlock()
	c := h.column(id)
	if c < 0 {
		return
	}
	live := 0.0
	if online {
		live = 1
	}
	for i, v := range []*float64{m.CPU, floated(m.RAMUsed), floated(m.RAMAvail), m.Temp, &live} {
		if v != nil {
			h.put(at, c+i, *v, i == historyFields-1)
		}
	}
}
func (h *history) service(at time.Time, id string, kib int) {
	i := slices.Index(historyServices, id)
	if i < 0 || kib <= 0 {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.put(at, i, float64(kib)/1024, false)
}
func (h *history) speech(now time.Time, list []voiceEvent) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, e := range list {
		if e.At <= 0 {
			continue
		}
		p := voicePoint{uint32(min(e.At, now.Unix())), int32(e.Piper), int32(e.Encode), int32(e.First), e.Fallback, uint8(reasonIndex(e.Reason))}
		if len(h.voice) < cap(h.voice) {
			h.voice = append(h.voice, p)
			continue
		}
		h.lost = max(h.lost, int64(h.voice[h.next].at))
		h.voice[h.next] = p
		h.next = (h.next + 1) % len(h.voice)
	}
}
func floated(v *int64) *float64 {
	if v == nil {
		return nil
	}
	return new(float64(*v))
}
func rank(sorted []int32, p int) int { return int(sorted[(len(sorted)*p+99)/100-1]) }
func span(list []voicePoint, pick func(voicePoint) int32, scratch []int32) (*int, *int) {
	scratch = scratch[:0]
	for _, v := range list {
		if x := pick(v); x > 0 {
			scratch = append(scratch, x)
		}
	}
	if len(scratch) == 0 {
		return nil, nil
	}
	slices.Sort(scratch)
	return new(rank(scratch, 50)), new(rank(scratch, 95))
}
func share(part, all int) *float64 {
	if all == 0 {
		return nil
	}
	return new(tenth(100 * float64(part) / float64(all)))
}

var voiceSpans = []func(voicePoint) int32{
	func(v voicePoint) int32 { return v.piper },
	func(v voicePoint) int32 { return v.encode },
	func(v voicePoint) int32 { return v.first },
}

func summarize(list []voicePoint, scratch []int32) ttsTotal {
	t := ttsTotal{Count: len(list)}
	for _, v := range list {
		if v.fallback {
			t.Fallback++
		}
	}
	t.FallbackPct = share(t.Fallback, t.Count)
	for i, to := range []*spanTotal{&t.Piper, &t.Encode, &t.First} {
		to.P50, to.P95 = span(list, voiceSpans[i], scratch)
	}
	return t
}
func (h *history) fill(v *metricsView) {
	h.mu.Lock()
	defer h.mu.Unlock()
	r := &h.rings[0]
	for i := range h.rings {
		if h.rings[i].step == int64(v.Step) {
			r = &h.rings[i]
		}
	}
	first := v.Start / r.step
	draw := func(s series, col int, round func(float64) float64) {
		for i := range s {
			if x, ok := r.get(first+int64(i), col); ok {
				s[i] = round(x)
			}
		}
	}
	for i, k := range historyServices {
		draw(v.Services[k].RSS, i, func(x float64) float64 { return max(1, math.Round(x)) })
	}
	for id, x := range v.Nodes {
		if c := h.column(id); c >= 0 {
			draw(x.CPU, c, tenth)
			draw(x.RAMUsed, c+1, math.Round)
			draw(x.RAMAvail, c+2, math.Round)
			draw(x.Temp, c+3, tenth)
			draw(x.Online, c+4, math.Round)
		}
	}
	list := make([]voicePoint, 0, len(h.voice))
	for _, p := range h.voice {
		if s := int64(p.at)/r.step - first; s >= 0 && s < int64(v.Points) {
			list = append(list, p)
			v.Summary.Reasons[voiceReasons[p.reason]]++
		}
	}
	slices.SortStableFunc(list, func(a, b voicePoint) int { return cmp.Compare(a.at, b.at) })
	scratch := make([]int32, 0, len(list))
	v.Summary.TTS = summarize(list, scratch)
	for i := range v.Points {
		slot, n := first+int64(i), 0
		for n < len(list) && int64(list[n].at)/r.step == slot {
			n++
		}
		part := list[:n]
		list = list[n:]
		if h.lost > 0 && slot <= h.lost/r.step || n == 0 && r.at[int(slot%int64(len(r.at)))] != slot {
			continue
		}
		t := summarize(part, scratch)
		v.TTS.Count[i], v.TTS.Fallback[i] = float64(t.Count), float64(t.Fallback)
		if t.FallbackPct != nil {
			v.TTS.FallbackPct[i] = *t.FallbackPct
		}
		for k, to := range []*spanSeries{&v.TTS.Piper, &v.TTS.Encode, &v.TTS.First} {
			if x := []spanTotal{t.Piper, t.Encode, t.First}[k]; x.P50 != nil {
				to.P50[i], to.P95[i] = float64(*x.P50), float64(*x.P95)
			}
		}
	}
	v.Memory = (h.bytes() + 1023) / 1024
}

func untilNext(now time.Time, lag time.Duration) time.Duration {
	step := historyStep * time.Second
	return now.Add(-lag).Truncate(step).Add(step + lag).Sub(now.Round(0))
}
func every(ctx context.Context, lag time.Duration, fn func(time.Time)) {
	for wait := lag; pause(ctx, wait); wait = untilNext(time.Now(), lag) {
		opaque(func() Reply { fn(time.Now()); return Reply{} })
	}
}
func (n *Node) record(ctx context.Context) {
	go every(ctx, 1500*time.Millisecond, n.recordLocal)
	go every(ctx, 2*time.Second, n.recordStation)
	go every(ctx, 2500*time.Millisecond, n.recordRemote)
}
func (n *Node) probed(kind string) []string {
	ids := []string{}
	for _, x := range n.nodeSet().Nodes {
		if kind == "" || x.Probe.Type == kind {
			ids = append(ids, x.ID)
		}
	}
	return ids
}
func readHost(b []byte) nodeMetrics {
	m, _ := nodeObject(b)
	return rawNodeMetrics(m)
}
func (n *Node) recordLocal(at time.Time) {
	n.past.alive(at)
	n.past.keep(n.probed(""))
	m := readHost(n.hostSample())
	for _, id := range n.probed("local") {
		n.past.node(at, id, true, m)
	}
	n.past.service(at, "panel", procInfo(os.Getpid()).rss)
	n.past.service(at, "piper", procInfo(piperIDs().Worker).rss)
}
func (n *Node) recordStation(at time.Time) {
	ids := n.probed("link")
	for turn := range 8 {
		b, _ := json.Marshal(n.logAt)
		r := n.call(Request{Op: "sample", Data: b})
		var v stationSample
		good := r.OK && json.Unmarshal(r.Data, &v) == nil && v.Cursor.Mark != ""
		if turn == 0 {
			m := nodeMetrics{}
			if good {
				m = readHost(v.Host)
			}
			for _, id := range ids {
				n.past.node(at, id, r.OK || r.Error != errUnavailable.Error(), m)
			}
			for k := range stationServices {
				n.past.service(at, k, v.RSS[k])
			}
		}
		if !good {
			return
		}
		n.logAt = v.Cursor
		n.past.speech(time.Now(), v.Voice)
		if !v.More {
			return
		}
	}
}
func (n *Node) recordRemote(at time.Time) {
	for id, v := range n.probes.collect(n.nodeSet()) {
		n.past.node(at, id, v.Status != "offline", v.Metrics)
	}
}
