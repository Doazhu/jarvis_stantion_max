package main

import (
	"slices"
	"testing"
	"time"

	"jarviscontrol/panel"
)

func TestLiveTransition(t *testing.T) {
	h := hubTest(t, envTest(t))
	now := time.Date(2026, 12, 29, 12, 0, 0, 0, msk)
	h.store.now = func() time.Time { return now }
	state := healthyStation()
	seed(h, state, localEdge())
	shot := func(step time.Duration) (panel.Frame, string) {
		t.Helper()
		now = now.Add(step)
		h.seen.at = time.Now()
		r := frameFrom(t, h.handle(Request{Op: "frame"}))
		return h.shown.last, r.State
	}
	steady := func(state string) panel.Frame {
		v := h.view()
		in := v.input(state, now)
		in.Phase = time.Duration(now.UnixMilli()%3_600_000) * time.Millisecond
		return panel.Render(h.loadPanel().config, in)
	}
	idle, s := shot(0)
	expect(t, s == "idle" && idle == steady("idle"))
	h.remote = nil
	seed(h, nil, localEdge())
	f, s := shot(time.Second)
	expect(t, s == "error" && f.Screen == idle.Screen && f.RefreshMS == 50 && f.Scene == steady("error").Scene)
	f, _ = shot(200 * time.Millisecond)
	expect(t, f.Screen != idle.Screen && f != steady("error"))
	again, _ := shot(0)
	expect(t, again == f)
	seed(h, state, localEdge())
	f, s = shot(50 * time.Millisecond)
	expect(t, s == "idle" && f.Screen == again.Screen)
	f, _ = shot(panel.Fade)
	expect(t, f == steady("idle"))
	h.panel.config.Display.Auto = false
	h.panel.config.Display.Scene = "weather"
	f, _ = shot(100 * time.Millisecond)
	expect(t, f.Scene == "weather" && f.RefreshMS == 50)
	f, _ = shot(time.Minute)
	expect(t, f == steady("idle"))
	h.panel.config.Display.Auto = true
	f, _ = shot(time.Minute)
	expect(t, f == steady("idle"))
	now = time.Date(2026, 12, 29, 22, 59, 59, 900_000_000, msk)
	shot(0)
	f, _ = shot(100 * time.Millisecond)
	top := (255*h.panel.config.Display.Brightness.Night + 99) / 100
	expect(t, f.Night && f.RefreshMS == 50 && int(slices.Max(f.Screen[:])) <= top)
	now = now.Add(-time.Hour)
	f, _ = shot(0)
	expect(t, f == steady("idle"))
}
