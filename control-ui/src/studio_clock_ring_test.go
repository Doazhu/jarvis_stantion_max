package main

import (
	"context"
	"os"
	"slices"
	"testing"
	"time"
)

func TestClockRingPattern(t *testing.T) {
	var sample ringSample
	expect(t, sample.clockPulse())
	for _, b := range []byte{25, 32, 56, 135, 218, 255} {
		for i := range 24 {
			sample[i*3] = b
			sample[i*3+1] = byte((int(b)*15 + 127) / 255)
			sample[i*3+2] = b / 2
			if i >= 10 && i <= 14 {
				sample[i*3] = byte(int(b) * 225 / 255)
				sample[i*3+2] = sample[i*3]
			}
		}
		expect(t, sample.clockPulse())
		for _, color := range [][3]byte{{0, 255, 0}, {0, 0, 255}, {0, 0, 0}, {255, 255, 255}} {
			other := sample
			copy(other[3:6], color[:])
			expect(t, !other.clockPulse())
		}
	}
}

func TestClockRingVoiceAndAlerts(t *testing.T) {
	level := 177
	ok := true
	armed := 0
	var writes []int
	s := &studioOutput{clock: testProgram(t).loop(), current: &studioGIF{}}
	r := &clockRing{
		pulse: func() bool { return ok },
		level: func() (int, error) { return level, nil },
		set:   func(x int) error { level = x; writes = append(writes, x); return nil },
		guard: func(original int) (func(), error) {
			armed++
			expect(t, original == 177)
			return func() { armed-- }, nil
		},
	}
	s.ring = r
	p := s.clock.program
	p.active = "clock"
	check := func(want int) {
		t.Helper()
		r.update(s.showingClock())
		if level != want || armed > 1 || (level == 0) != (armed == 1) {
			t.Fatal(level, armed, want)
		}
	}
	check(0)
	check(0)
	p.event("listening", time.Now())
	check(177)
	p.event("thinking", time.Now())
	check(177)
	p.event("speaking", time.Now())
	check(177)
	p.event("idle", time.Now())
	check(0)
	ok = false
	check(177) // Unknown signal, including microphone mute.
	ok = true
	check(0)
	p.alarm = true
	check(177)
	p.alarm = false
	check(0)
	p.active = "music"
	check(177)
	expect(t, slices.Equal(writes, []int{0, 177, 0, 177, 0, 177, 0, 177}))
	s.clock.program = nil
	check(0)
	s.clock.overlay = "listening"
	check(177)
	s.clock.overlay = ""
	check(0)
	level = 42 // External change takes precedence.
	check(42)
	check(42)
	s.reset = true
	check(42)
}
func TestClockRingFailOpen(t *testing.T) {
	writes := 0
	r := clockRing{pulse: func() bool { return true }, level: func() (int, error) { return 200, nil },
		set:   func(int) error { writes++; return nil },
		guard: func(int) (func(), error) { return nil, errPerm }}
	r.update(true)
	r.update(true)
	expect(t, writes == 0 && r.release == nil)
}

func TestClockRingRestoreOnEOF(t *testing.T) {
	path := t.TempDir() + "/brightness"
	for _, test := range []struct{ level, want string }{{"0\n", "177\n"}, {"14\n", "14\n"}} {
		mustOK(t, os.WriteFile(path, []byte(test.level), 0600))
		release, err := monitorBacklight("/bin/sh", path, 177)
		mustOK(t, err)
		release()
		data, err := os.ReadFile(path)
		mustOK(t, err)
		expect(t, string(data) == test.want)
	}
}

func TestClockRingShutdownKeepsProfile(t *testing.T) {
	ctx, stop := context.WithCancel(context.Background())
	s := newStudioOutput(t.TempDir(), func(string, bool) bool { return false })
	s.clock = testProgram(t).loop()
	s.clock.program.active = "clock"
	s.current = &studioGIF{}
	released := false
	s.ring = &clockRing{level: func() (int, error) { return 0, nil }, original: 88,
		set:     func(n int) error { expect(t, n == 88); return nil },
		release: func() { released = true }}
	stop()
	s.monitorClockRing(ctx)
	expect(t, released && s.clock != nil && s.clock.program.profile.Theme == "jc-cats" && s.ring == nil)
}
