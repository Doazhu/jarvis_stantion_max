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
	program *liveProgram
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
	s.notifyListening()
	return syncDir(filepath.Dir(s.profile)) == nil
}

func (s *studioOutput) applyDial(b []byte, now time.Time) Reply {
	d, ok := parseDial(b)
	if !ok {
		return outcome(errData)
	}
	return s.applyProfile(&dialLoop{dial: d}, d, now)
}

func (s *studioOutput) applyProfile(loop *dialLoop, profile any, now time.Time) Reply {
	if !s.send("", false) {
		return fail(noSDK)
	}
	data, err := json.Marshal(profile)
	if err != nil || !s.ensurePending() || atomicFile(s.profile, data) != nil {
		return outcome(errPerm)
	}
	s.markFetched()
	s.cancelAuto()
	s.history = nil
	if s.clock != nil && s.clock.cancel != nil {
		s.clock.cancel()
	}
	s.clock = loop
	s.reset = false
	s.notifyListening()
	s.reason = ""
	if loop.program != nil {
		if !s.startProgram(now) {
			return fail(s.reason)
		}
		return s.status(true)
	}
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
	data, err := s.clockGIF(now)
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

func (s *studioOutput) clockGIF(now time.Time) ([]byte, error) {
	in := s.clock.input
	if s.weather.fresh(now) {
		in.Temperature = &s.weather.Temp
		in.Expires = s.weather.expiry()
		in.Weather = s.weather.icon()
	}
	return dialGIF(s.clock.dial, now, in)
}

// Read optional sources off the display lock, only while selected. Never
// persist media metadata or pass arbitrary log lines into the renderer.
func (s *studioOutput) dialSources(ctx context.Context, l *dialLoop) {
	timer := l.program != nil || slices.Contains(l.dial.Widgets, "timer")
	track := slices.Contains(l.dial.Widgets, "track")
	var timerEnd, refreshTrack, lastMedia, refreshMute time.Time
	var title string
	playing, muted := false, false
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		now := time.Now()
		left, valid := -1, false
		if timer {
			timerEnd = time.Time{}
			left, valid = readTimer()
			if valid && left > 0 {
				timerEnd = time.Unix(now.Unix()+int64(left), 0)
			}
		}
		if (track || l.program != nil) && !now.Before(refreshTrack) {
			data := dumpsys("media_session")
			if len(data) > 0 {
				playing, title = clockMedia(string(data), track)
				lastMedia = now
			} else if now.Sub(lastMedia) > 5*time.Second {
				playing, title = false, ""
			}
			refreshTrack = now.Add(1500 * time.Millisecond)
		}
		if l.program != nil && !l.program.profile.IdleClock && !now.Before(refreshMute) {
			_, music, ok := strings.Cut(string(dumpsys("audio")), "- STREAM_MUSIC:")
			music, _, _ = strings.Cut(music, "\n- STREAM_")
			muted = ok && strings.Contains(music, "Muted: true")
			refreshMute = now.Add(15 * time.Second)
		}
		s.mu.Lock()
		if s.clock != l {
			s.mu.Unlock()
			return
		}
		if p := l.program; p != nil {
			p.muted = muted
			if p.playing != playing {
				if !playing && p.playing {
					p.resumeMusic = now.Add(1200 * time.Millisecond)
				}
				p.playing = playing
				l.dirty = true
			}
			if valid {
				p.left, p.alarm = left, left == 0
			} else {
				p.left, p.alarm = -1, false
			}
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

// Sessions are independent. A paused Spotify entry must not mask active
// SDK playback or leak a different application's metadata into the widget.
func clockMedia(data string, title bool) (bool, string) {
	for _, session := range strings.Split(data, "package=")[1:] {
		name, _, _ := strings.Cut(session, "\n")
		switch strings.TrimSpace(name) {
		case "com.spotify.tv.android", "com.yandex.io.sdk", "com.yandex.tv.music", "ru.yandex.music":
		default:
			continue
		}
		state := mediaRx.FindStringSubmatch(session)
		if len(state) != 2 || state[1] != "3" {
			continue
		}
		if title {
			return true, mediaTitle(session)
		}
		return true, ""
	}
	return false, ""
}

func mediaTitle(session string) string {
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
