package main

import (
	"context"
	"encoding/base64"
	"math"
	"slices"
	"time"

	"jarviscontrol/led"
	"jarviscontrol/panel"
	"jarviscontrol/studio"
)

// One atomic profile owns both foreground reactions and the return screen.
// Older dial-only and five-clip requests retain their original wire format.
type displayProgram struct {
	Theme      string              `json:"theme"`
	Dial       studio.Dial         `json:"dial"`
	IdleClock  bool                `json:"idle_clock"`
	MusicClock bool                `json:"music_clock"`
	Clips      map[string]led.Clip `json:"clips"`
}

func parseProgram(b []byte) *displayProgram {
	var v displayProgram
	if len(b) > led.MaxBytes || !requireExact(b, &v) || v.Dial.Widgets == nil || v.Dial.Validate() != nil || len(v.Clips) != len(studio.States)+1 {
		return nil
	}
	switch v.Theme {
	case "jc-cats", "jc-sora", "jc-drake", "jc-arcade":
	default:
		return nil
	}
	if !slices.Contains(v.Dial.Widgets, "text") {
		v.Dial.Text.Value = ""
	}
	for _, name := range append(slices.Clone(studio.States), "music") {
		c := v.Clips[name]
		if len(c.Frames) > 12 || !c.Valid() {
			return nil
		}
	}
	return &v
}

func (v *displayProgram) loop() *dialLoop {
	return &dialLoop{dial: v.Dial, program: &liveProgram{profile: v, left: -1}}
}

type liveProgram struct {
	profile                              *displayProgram
	active, voice, retryScene            string
	voiceUntil, resumeMusic              time.Time
	playing, ducked, alarm, observerDown bool
	muted, followUp                      bool
	left, gain                           int
	nextTimer, due, nextAttempt          time.Time
	check                                frontCheck
}

func (p *liveProgram) status(out object) {
	out["theme"], out["auto"] = p.profile.Theme, p.active
	out["clock"] = p.active == "clock"
	out["idle_clock"], out["music_clock"] = p.profile.IdleClock, p.profile.MusicClock
	out["playing"], out["left"] = p.playing, p.left
	if p.check.known {
		out["matrix_match"] = p.check.match
	}
	if p.active == "listening" && p.followUp {
		out["follow_up"] = true
	}
	if p.listeningOverlay() {
		out["overlay"] = "listening"
	}
	if out["reason"] == "" {
		switch {
		case p.observerDown:
			out["reason"] = "Повторяю подключение к голосовым событиям."
		case p.listeningOverlay() && p.followUp:
			out["reason"] = "Джарвис ждёт продолжения. На экране штатный индикатор."
		case p.listeningOverlay():
			out["reason"] = "Джарвис слушает. На экране штатный индикатор."
		case p.check.known && !p.check.match:
			out["reason"] = "SDK сменил кадр. Восстанавливаю сцену."
		}
	}
}

// The SDK can keep its own listening indicator above a downloaded GIF,
// including the follow-up turn. No new directives until it releases focus.
func (p *liveProgram) listeningOverlay() bool {
	return p.active == "listening" && p.check.known && p.check.misses >= 2
}

func (p *liveProgram) event(state string, now time.Time) {
	switch state {
	case "listening", "thinking", "speaking":
		p.followUp = state == "listening" && (p.voice == "speaking" || p.followUp)
		if p.voice == "" {
			p.ducked = p.playing || now.Before(p.resumeMusic)
		}
		p.voice, p.voiceUntil = state, now.Add(120*time.Second)
	case "idle":
		if p.voice != "" && p.ducked {
			p.resumeMusic = now.Add(2 * time.Second)
		}
		p.voice, p.ducked, p.followUp = "", false, false
	}
}

func (p *liveProgram) scene(now time.Time, mode string) (string, int) {
	d := p.profile.Dial
	sc := d.Screen.Schedule
	night := (panel.Schedule{Enabled: sc.Enabled, Start: sc.Start, End: sc.End}).Active(now)
	gain := d.Screen.Brightness
	if night {
		gain = min(gain, d.Screen.NightMax)
	}
	if p.voice != "" && !now.Before(p.voiceUntil) {
		p.event("idle", now)
	}
	switch {
	case p.voice != "":
		return p.voice, gain
	case p.alarm:
		return "notify", gain
	case p.left > 0:
		return "timer", gain
	case p.playing || now.Before(p.resumeMusic):
		if !p.profile.MusicClock {
			return "music", gain
		}
	case !p.profile.IdleClock:
		switch mode {
		case "guest", "fallback", "night":
			return mode, gain
		}
		if night {
			return "night", gain
		}
		if p.muted || mode == "mute" {
			return "mute", gain
		}
		return "idle", gain
	}
	return "clock", gain
}

func (s *studioOutput) ambient(now time.Time) string {
	if now.Before(s.fallbackUntil) {
		return "fallback"
	}
	return s.mode
}

// Source clips include the scene's own gain. Screen gain is evaluated on
// the Station at playback time, independent of the browser's day/night demo.
func sceneClip(c led.Clip, gain int) led.Clip {
	if gain == 100 {
		return c
	}
	mult := math.Pow(float64(gain)/100, 1.5)
	out := led.Clip{Frames: make([]string, len(c.Frames)), Delays: c.Delays}
	for i, f := range c.Frames {
		b, _ := base64.StdEncoding.DecodeString(f)
		for j, v := range b {
			if v != 0 && gain != 0 {
				b[j] = byte(max(1, math.Round(float64(v)*mult)))
			} else {
				b[j] = 0
			}
		}
		out.Frames[i] = base64.StdEncoding.EncodeToString(b)
	}
	return out
}

func (s *studioOutput) startProgram(now time.Time) bool {
	l := s.clock
	ctx, cancel := context.WithCancel(context.Background())
	l.cancel = cancel
	l.input.Status = "Жду"
	events := make(chan string, 12)
	go s.watch(ctx, events)
	go s.dialSources(ctx, l)
	go s.programEvents(ctx, l, events)
	return s.updateProgram(now)
}

// React to SDK transitions immediately. Metadata readers (notably
// dumpsys) run separately and cannot delay a short BUSY state.
func (s *studioOutput) programEvents(ctx context.Context, l *dialLoop, events chan string) {
	ticker := time.NewTicker(120 * time.Millisecond)
	defer ticker.Stop()
	var restart time.Time
	for {
		var state string
		var closed bool
		select {
		case <-ctx.Done():
			return
		case v, ok := <-events:
			state, closed = v, !ok
		case <-ticker.C:
		}
		s.mu.Lock()
		if s.clock != l || ctx.Err() != nil {
			s.mu.Unlock()
			return
		}
		now := time.Now()
		p := l.program
		if closed {
			events = nil
			p.observerDown = true
			restart = now.Add(5 * time.Second)
			state = "idle"
		} else if events == nil && !now.Before(restart) {
			events = make(chan string, 12)
			go s.watch(ctx, events)
			p.observerDown = false
		}
		if state != "" {
			p.event(state, now)
		}
		s.updateProgram(now)
		s.mu.Unlock()
	}
}

// Called under s.mu. Only the current desired scene may retry. A delayed
// foreground download must never schedule a replay after IDLE or Stop.
func (s *studioOutput) updateProgram(now time.Time) bool {
	l := s.clock
	p := l.program
	scene, gain := p.scene(now, s.ambient(now))
	if p.retryScene != "" && p.retryScene != scene {
		p.nextAttempt, p.retryScene, s.reason = time.Time{}, "", ""
	}
	if now.Before(p.nextAttempt) {
		return false
	}
	changed := scene != p.active || gain != p.gain
	elapsed := now.Sub(l.sent)
	wall := now.Round(0).Sub(l.sent.Round(0))
	due := now.Add(time.Duration(p.left) * time.Second)
	refresh := scene == "clock" && (l.dirty || elapsed >= dialRenew || (elapsed-wall).Abs() >= time.Second)
	if scene == "timer" && (!now.Before(p.nextTimer) || due.Sub(p.due).Abs() > 1500*time.Millisecond) {
		refresh = true
	}
	retry := p.retryScene == scene
	if !retry && !changed && !refresh && !now.Before(p.check.next) {
		retry = p.check.retry(now, l.sent, s.current, s.readFront) && !p.listeningOverlay()
		if n := len(s.history); n > 0 && p.check.known && (p.check.match || p.check.misses >= 2) {
			s.history[n-1].MatrixMatch = new(p.check.match)
		}
	}
	if !changed && !refresh && !retry {
		return true
	}
	var data []byte
	var err error
	switch scene {
	case "clock":
		if p.playing {
			l.input.Status = "Музыка"
		} else {
			l.input.Status = "Жду"
		}
		data, err = s.clockGIF(now)
	case "timer":
		data, err = countdown(sceneClip(p.profile.Clips[scene], gain), p.left)
	default:
		data, err = sceneClip(p.profile.Clips[scene], gain).Encode()
	}
	s.markFetched()
	if err != nil || !s.draw(data, scene != "clock") {
		s.reason = "Нет подтверждения SDK. Повторяю отправку."
		p.nextAttempt, p.retryScene = now.Add(time.Second), scene
		return false
	}
	p.nextAttempt, p.retryScene = time.Time{}, ""
	if scene == "timer" {
		p.nextTimer, p.due = now.Add(28*time.Second), due
	}
	if scene == "clock" {
		l.dirty = false
	}
	if changed {
		s.record(scene)
		s.history[len(s.history)-1].FollowUp = scene == "listening" && p.followUp
	}
	p.active, p.gain = scene, gain
	p.check.sent(now, retry)
	l.sent = now
	s.reason = ""
	return true
}
