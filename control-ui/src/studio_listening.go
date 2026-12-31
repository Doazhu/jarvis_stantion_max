package main

import (
	"context"
	"os"
	"time"

	"jarviscontrol/led"
)

// The SDK renders these three transitions above draw_led_screen. Keep its
// frame counts, 20 ms cadence and infinite repeat. No other animation is owned.
var listeningParts = [...]struct {
	name   string
	frames int
}{
	{"01-activation.gif", 38},
	{"02-activation-to-listening.gif", 63},
	{"03-listening-loop.gif", 167},
}

type listeningImages [len(listeningParts)][]byte

func renderListening(clip led.Clip, gain int) (listeningImages, error) {
	var images listeningImages
	if gain < 0 || gain > 100 || !clip.Valid() {
		return images, led.ErrClip
	}
	c := sceneClip(clip, gain)
	cycle, offset := 0, 0
	for _, delay := range c.Delays {
		cycle += delay
	}
	for part, spec := range listeningParts {
		duration := spec.frames * 2 // centiseconds
		total := duration
		if part == len(listeningParts)-1 {
			// End the sustained loop at the same phase at which it started.
			total = cycle * max(1, (duration+cycle/2)/cycle)
		}
		out := led.Clip{Frames: make([]string, spec.frames), Delays: make([]int, spec.frames)}
		for i := range spec.frames {
			phase := (offset + i*2*total/duration) % cycle
			frame := 0
			for phase >= c.Delays[frame] {
				phase -= c.Delays[frame]
				frame++
			}
			out.Frames[i], out.Delays[i] = c.Frames[frame], 2
		}
		data, err := out.EncodeLoop()
		if err != nil {
			return listeningImages{}, err
		}
		images[part] = data
		offset += duration
	}
	return images, nil
}

// Only provisioned stations have an owner-only listening directory. A
// browser cannot opt in, select a path or provide a replacement GIF file.
var listeningLabel func(*os.File, string, bool) error

func newListening(dir string) *listeningSync {
	if listeningLabel == nil || os.Geteuid() != 0 {
		return nil
	}
	if _, err := os.Lstat(dir); os.IsNotExist(err) {
		return nil
	}
	return &listeningSync{
		store:  &listeningStore{dir: dir, sdk: "/data/data", label: listeningLabel},
		wake:   make(chan struct{}, 1),
		status: "pending",
	}
}

type listeningTarget struct {
	program  *displayProgram // immutable after parseProgram
	dialOnly bool
	gain     int
}

type listeningSync struct {
	store  *listeningStore
	wake   chan struct{}
	status string // protected by studioOutput.mu
}

func (s *studioOutput) listeningTarget(now time.Time) listeningTarget {
	if s.clock == nil || s.clock.program == nil {
		return listeningTarget{dialOnly: s.clock != nil}
	}
	p := s.clock.program.profile
	gain, _ := p.Dial.BrightnessAt(now)
	return listeningTarget{program: p, gain: gain}
}

func (s *studioOutput) notifyListening() {
	if l := s.listening; l != nil {
		l.status = "pending"
		select {
		case l.wake <- struct{}{}:
		default:
		}
	}
}

func (s *studioOutput) syncListening(target listeningTarget, images listeningImages) string {
	if target.program == nil && !target.dialOnly {
		// Only an absent profile means "restore stock". A broken profile
		// must not silently remove a previously working theme.
		if _, err := os.Lstat(s.profile); !os.IsNotExist(err) {
			return "conflict"
		}
	}
	if target.program != nil && images[0] == nil {
		return "conflict"
	}
	if err := s.listening.store.sync(images); err != nil {
		if os.IsNotExist(err) {
			return "pending"
		}
		return "conflict"
	}
	if target.program == nil {
		return "stock"
	}
	return "ready"
}

// One worker serializes profile changes and day/night boundaries. Encoding
// and fsync never hold the voice event lock. Recheck for stock files after
// the SDK finishes starting, even if the hub is offline.
func (s *studioOutput) maintainListening(ctx context.Context) {
	l := s.listening
	if l == nil {
		return
	}
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	var previous listeningTarget
	var images listeningImages
	var next, missingSince time.Time
	for {
		if ctx.Err() != nil {
			return
		}
		now := time.Now()
		s.mu.Lock()
		target := s.listeningTarget(now)
		s.mu.Unlock()
		if previous != target || !now.Before(next) {
			if previous != target {
				missingSince = time.Time{}
				images = listeningImages{}
				if target.program != nil {
					// An encoding error leaves an empty array. syncListening
					// treats that as a conflict, never as a stock request.
					images, _ = renderListening(target.program.Clips["listening"], target.gain)
				}
			}
			status := s.syncListening(target, images)
			if status != "pending" {
				missingSince = time.Time{}
			} else if missingSince.IsZero() {
				missingSince = now
			} else if now.Sub(missingSince) >= 20*time.Second {
				status = "conflict"
			}
			s.mu.Lock()
			if target != s.listeningTarget(time.Now()) {
				s.mu.Unlock()
				next = time.Time{}
				previous = target
				continue
			}
			l.status = status
			s.mu.Unlock()
			previous = target
			next = now.Add(10 * time.Second)
			if status == "pending" {
				next = now.Add(time.Second)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-l.wake:
			next = time.Time{}
		case <-ticker.C:
		}
	}
}
