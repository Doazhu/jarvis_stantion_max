package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"jarviscontrol/led"
	"jarviscontrol/studio"
)

const (
	dialLimit    = 2048
	dialStep     = 200 * time.Millisecond
	dialDuration = 55 * time.Second
	dialRenew    = 48 * time.Second
)

type dialLoop struct {
	dial    studio.Dial
	sent    time.Time
	input   studio.DialInput
	dirty   bool
	cancel  context.CancelFunc
	events  chan string
	overlay string
	until   time.Time
}

// Voice interaction replaces a playing GIF. Yield the display to the SDK
// until it signals IDLE. Consume a short interaction even between two ticks.
func (l *dialLoop) pollOverlay(now time.Time) (released bool) {
	// The tick is the only receiver. Process just the buffered events.
	for range len(l.events) {
		switch state := <-l.events; state {
		case "listening", "thinking", "speaking":
			l.overlay = state
			l.until = now.Add(120 * time.Second)
		case "idle":
			if l.overlay != "" {
				l.overlay, released = "", true
			}
		}
	}
	if l.overlay != "" && !now.Before(l.until) {
		l.overlay, released = "", true
	}
	return released && l.overlay == ""
}

func parseDial(b []byte) (studio.Dial, bool) {
	var d studio.Dial
	ok := len(b) <= dialLimit && requireExact(b, &d) && d.Widgets != nil && d.Validate() == nil
	if !slices.Contains(d.Widgets, "text") {
		d.Text.Value = ""
	}
	return d, ok
}

// The SDK receives a finite, timestamped sequence. Never enable endless
// playback for a clock, even if consecutive frames are identical.
func dialGIF(d studio.Dial, at time.Time, in studio.DialInput) ([]byte, error) {
	var c led.Clip
	var last [led.Pixels]byte
	const delay = int(dialStep / (10 * time.Millisecond))
	start := at.In(msk).Round(dialStep)
	for dt := time.Duration(0); dt < dialDuration; dt += dialStep {
		pixels := d.Frame(start.Add(dt), in)
		n := len(c.Frames)
		if n > 0 && last == pixels && c.Delays[n-1]+delay <= 1000 {
			c.Delays[n-1] += delay
			continue
		}
		c.Frames = append(c.Frames, base64.StdEncoding.EncodeToString(pixels[:]))
		c.Delays = append(c.Delays, delay)
		last = pixels
	}
	return c.Encode()
}

func (s *studioOutput) ensurePending() bool {
	if !s.pending {
		if atomicFile(s.marker, []byte("1\n")) != nil {
			return false
		}
		s.pending = true
	}
	return true
}

func (s *studioOutput) clearDial() bool {
	if s.clock == nil {
		return true
	}
	if err := os.Remove(s.profile); err != nil && !os.IsNotExist(err) {
		return false
	}
	if s.clock.cancel != nil {
		s.clock.cancel()
	}
	s.clock = nil
	return syncDir(filepath.Dir(s.profile)) == nil
}

func (s *studioOutput) applyDial(b []byte, now time.Time) Reply {
	d, ok := parseDial(b)
	if !ok {
		return outcome(errData)
	}
	if !s.send("", false) {
		return fail(noSDK)
	}
	data, err := json.Marshal(d)
	if err != nil || !s.ensurePending() || atomicFile(s.profile, data) != nil {
		return outcome(errPerm)
	}
	s.markFetched()
	s.cancelAuto()
	s.history = nil
	if s.clock != nil && s.clock.cancel != nil {
		s.clock.cancel()
	}
	s.clock = &dialLoop{dial: d}
	s.reset = false
	s.reason = ""
	if !s.renewDial(now) {
		return fail(s.reason)
	}
	return s.status(true)
}

func (s *studioOutput) tickDial(now time.Time) {
	l := s.clock
	if s.current == nil {
		if now.Before(s.retry) {
			return
		}
		// A private profile may predate the SDK during a device boot.
		if !s.send("", false) || !s.ensurePending() {
			s.reason = noSDK
			s.retry = now.Add(10 * time.Second)
			return
		}
	} else {
		elapsed := now.Sub(l.sent)
		wall := now.Round(0).Sub(l.sent.Round(0))
		if elapsed >= 0 && elapsed < dialRenew && (elapsed-wall).Abs() < time.Second && !l.dirty {
			return
		}
	}
	s.renewDial(now)
}

func (s *studioOutput) renewDial(now time.Time) bool {
	l := s.clock
	if l.sent.IsZero() {
		ctx, cancel := context.WithCancel(context.Background())
		l.cancel = cancel
		l.events = make(chan string, 8)
		go s.watch(ctx, l.events)
		if slices.Contains(l.dial.Widgets, "status") {
			l.input.Status = "Жду"
		}
		if slices.Contains(l.dial.Widgets, "track") || slices.Contains(l.dial.Widgets, "timer") {
			go s.dialSources(ctx, l)
		}
	}
	in := l.input
	if s.weather.fresh(now) {
		in.Temperature = &s.weather.Temp
		in.Expires = s.weather.expiry()
	}
	data, err := dialGIF(l.dial, now, in)
	if err != nil || !s.draw(data, false) {
		s.stop()
		s.reason = "Не удалось обновить циферблат. Запрошен штатный экран."
		return false
	}
	l.sent, l.dirty = now, false
	s.reason = ""
	s.retry = now.Add(15 * time.Second)
	return true
}

// Read optional sources off the display lock, only while selected. Never
// persist media metadata or pass arbitrary log lines into the renderer.
func (s *studioOutput) dialSources(ctx context.Context, l *dialLoop) {
	timer := slices.Contains(l.dial.Widgets, "timer")
	track := slices.Contains(l.dial.Widgets, "track")
	var timerEnd, refreshTrack time.Time
	var title string
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		now := time.Now()
		if timer {
			timerEnd = time.Time{}
			if left, ok := readTimer(); ok && left > 0 {
				timerEnd = time.Unix(now.Unix()+int64(left), 0)
			}
		}
		if track && !now.Before(refreshTrack) {
			title = clockTrack(string(dumpsys("media_session")))
			refreshTrack = now.Add(15 * time.Second)
		}
		s.mu.Lock()
		if s.clock != l {
			s.mu.Unlock()
			return
		}
		if l.input.TimerEnd != timerEnd || l.input.Track != title {
			l.input.TimerEnd, l.input.Track = timerEnd, title
			l.dirty = true
		}
		s.mu.Unlock()
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func clockTrack(data string) string {
	_, session, ok := strings.Cut(data, "package=com.spotify.tv.android")
	if !ok {
		return ""
	}
	session, _, _ = strings.Cut(session, "\n    package=")
	state := mediaRx.FindStringSubmatch(session)
	if len(state) != 2 || state[1] != "3" {
		return ""
	}
	for _, line := range strings.Split(session, "\n") {
		if !strings.HasPrefix(strings.TrimSpace(line), "metadata:") {
			continue
		}
		_, desc, ok := strings.Cut(line, "description=")
		if !ok {
			continue
		}
		title, _, _ := strings.Cut(desc, ", ")
		title = strings.TrimSpace(title)
		if title != "null" && studio.Line(title, 80) {
			return title
		}
	}
	return ""
}
