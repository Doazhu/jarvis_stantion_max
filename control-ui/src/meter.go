package main

import (
	"context"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	meterStep = 5 * time.Second
	meterKeep = 8
)

type hostTick struct {
	at           time.Time
	all, idle    uint64
	rx, tx       uint64
	cpuOK, netOK bool
}
type hostRates struct{ cpu, rx, tx *float64 }
type hostMeter struct {
	mu    sync.Mutex
	ticks []hostTick
}

func parseStat(s string) (uint64, uint64, bool) {
	line, _, _ := strings.Cut(s, "\n")
	a := strings.Fields(line)
	if len(a) < 6 || a[0] != "cpu" {
		return 0, 0, false
	}
	var all, idle uint64
	for i := 1; i < min(len(a), 9); i++ {
		v, e := strconv.ParseUint(a[i], 10, 64)
		if e != nil {
			return 0, 0, false
		}
		all += v
		if i == 4 || i == 5 {
			idle += v
		}
	}
	return all, idle, all > 0
}

var trafficLinks = []string{"eth", "en", "wl", "ww", "rmnet_data"}

func parseTraffic(s string) (uint64, uint64, bool) {
	var rx, tx uint64
	found := false
	for line := range strings.Lines(s) {
		i := strings.LastIndexByte(line, ':')
		if i < 0 || !slices.ContainsFunc(trafficLinks, func(p string) bool { return strings.HasPrefix(strings.TrimSpace(line[:i]), p) }) {
			continue
		}
		a := strings.Fields(line[i+1:])
		if len(a) < 9 {
			return 0, 0, false
		}
		in, e := strconv.ParseUint(a[0], 10, 64)
		out, e2 := strconv.ParseUint(a[8], 10, 64)
		if e != nil || e2 != nil {
			return 0, 0, false
		}
		rx, tx, found = rx+in, tx+out, true
	}
	return rx, tx, found
}
func tenth(v float64) float64 { return math.Round(v*10) / 10 }
func (h *hostMeter) tick() {
	t := hostTick{at: time.Now()}
	t.all, t.idle, t.cpuOK = parseStat(string(small("/proc/stat")))
	t.rx, t.tx, t.netOK = parseTraffic(string(small("/proc/net/dev")))
	h.add(t)
}
func (h *hostMeter) add(t hostTick) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.ticks) == meterKeep {
		copy(h.ticks, h.ticks[1:])
		h.ticks = h.ticks[:meterKeep-1]
	}
	h.ticks = append(h.ticks, t)
}
func (h *hostMeter) rates(span time.Duration) hostRates {
	h.mu.Lock()
	defer h.mu.Unlock()
	var r hostRates
	last := len(h.ticks) - 1
	if last < 1 {
		return r
	}
	b := h.ticks[last]
	a := h.ticks[last-1]
	for _, t := range h.ticks[:last] {
		if b.at.Sub(t.at) <= span+meterStep/5 {
			a = t
			break
		}
	}
	if a.cpuOK && b.cpuOK && b.all > a.all && b.idle >= a.idle && b.all-a.all >= b.idle-a.idle {
		r.cpu = new(tenth(100 * (1 - float64(b.idle-a.idle)/float64(b.all-a.all))))
	}
	if s := b.at.Sub(a.at).Seconds(); a.netOK && b.netOK && s > 0 && b.rx >= a.rx && b.tx >= a.tx {
		r.rx = new(tenth(float64(b.rx-a.rx) / 1024 / s))
		r.tx = new(tenth(float64(b.tx-a.tx) / 1024 / s))
	}
	return r
}
func (h *hostMeter) run(ctx context.Context) {
	h.tick()
	for wait := time.Second; pause(ctx, wait); wait = meterStep {
		h.tick()
	}
}
func pause(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}
