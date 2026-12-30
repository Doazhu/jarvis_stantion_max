package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image/gif"
	"io"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"jarviscontrol/led"
	"jarviscontrol/studio"
)

func testProgram(t *testing.T) *displayProgram {
	d, ok := parseDial(dialCmd().Data)
	expect(t, ok)
	p := &displayProgram{Theme: "jc-cats", Dial: d, IdleClock: true, Clips: map[string]led.Clip{}}
	for i, name := range append(slices.Clone(studio.States), "music") {
		row := make([]byte, 400)
		row[i] = 255
		f := base64.StdEncoding.EncodeToString(row)
		p.Clips[name] = led.Clip{Frames: []string{f, f}, Delays: []int{20, 20}}
	}
	return p
}

func TestProgramWire(t *testing.T) {
	for _, theme := range []string{"jc-cats", "jc-drake", "jc-sora", "jc-arcade"} {
		p := testProgram(t)
		p.Theme = theme
		p.Dial.Text.Value = "X"
		raw := packedCompact(p)
		v := parseProgram(raw)
		expect(t, v != nil && v.Dial.Text.Value == "" && len(v.Clips) == 11)
		q := Request{Op: "studio-program", Data: raw, Confirm: "studio-program"}
		expect(t, allowed(q))
		for _, bad := range []Request{{Op: q.Op, Data: raw}, {Op: q.Op, Data: raw, Confirm: q.Op, Rev: "live"}, {Op: q.Op, Data: raw, Confirm: q.Op, Item: "screen"}, {Op: q.Op, Data: bytes.Repeat([]byte(" "), led.MaxBytes+1), Confirm: q.Op}} {
			expect(t, !allowed(bad))
		}
	}
	for _, change := range []func(*displayProgram){
		func(v *displayProgram) { v.Theme = "other" },
		func(v *displayProgram) { v.Dial.Screen.Brightness = 101 },
		func(v *displayProgram) { delete(v.Clips, "music") },
		func(v *displayProgram) { v.Clips["fake"] = v.Clips["idle"] },
		func(v *displayProgram) { v.Clips["listening"] = led.Clip{} },
		func(v *displayProgram) { v.Clips["timer"].Delays[0] = 0 },
		func(v *displayProgram) { v.Clips["thinking"].Frames[0] = "bad" },
		func(v *displayProgram) { v.Dial.Widgets = []string{"temp", "temp"} },
	} {
		v := testProgram(t)
		change(v)
		expect(t, parseProgram(packedCompact(v)) == nil)
	}
}

func TestProgramPriorityAndLevels(t *testing.T) {
	v := testProgram(t)
	p := v.loop().program
	now := time.Date(2026, 12, 30, 15, 0, 0, 0, msk)
	want := func(name string) {
		t.Helper()
		got, _ := p.scene(now, "")
		if got != name {
			t.Fatalf("got %v, want %v", got, name)
		}
	}
	want("clock")
	p.playing = true
	want("music")
	for _, raw := range []string{"LISTENING", "BUSY, seq=2", "SPEAKING, seq=3"} {
		state := aliceEvent("[alice_state_machine.cpp:423] onAliceStateChanged: " + raw)
		p.event(state, now)
		want(state)
		now = now.Add(90 * time.Millisecond)
	}
	p.playing = false
	p.event("idle", now)
	want("music")
	now = now.Add(2200 * time.Millisecond)
	want("clock")
	p.playing = true
	p.profile.MusicClock = true
	want("clock")
	p.left = 115
	want("timer")
	p.event("listening", now)
	want("listening")
	p.event("idle", now)
	want("timer")
	p.left = 0
	p.alarm = true
	want("notify")
	p.left, p.alarm, p.playing = -1, false, false
	p.profile.IdleClock = false
	now = now.Add(3 * time.Second)
	want("idle")
	p.muted = true
	want("mute")
	p.muted = false
	for _, mode := range []string{"night", "guest", "mute", "fallback"} {
		name, _ := p.scene(now, mode)
		expect(t, name == mode)
	}
	now = now.Add(9 * time.Hour)
	state, cap := p.scene(now, "")
	expect(t, state == "night" && cap == 15)
	p.event("thinking", now)
	now = now.Add(121 * time.Second)
	want("night")
	out := sceneClip(v.Clips["idle"], cap)
	b, e := base64.StdEncoding.DecodeString(out.Frames[0])
	mustOK(t, e)
	expect(t, b[0] == 15 && v.Clips["idle"].Frames[0] != out.Frames[0])
}

func TestFrontRetryBounded(t *testing.T) {
	now := time.Now()
	c := frontCheck{}
	c.sent(now, false)
	g := &studioGIF{got: make(chan struct{})}
	expect(t, !c.retry(now.Add(300*time.Millisecond), now, g, nil))
	expect(t, c.retry(now.Add(1500*time.Millisecond), now, g, nil))
	c.sent(now, true)
	c.sent(now, true)
	c.sent(now, true)
	expect(t, !c.retry(now.Add(3*time.Second), now, g, nil))
	expect(t, c.retry(now.Add(10*time.Second), now, g, nil))
	close(g.got)
	c.sent(now, false)
	expect(t, !c.retry(now.Add(time.Second), now, g, func() (frontMask, bool) { return frontMask{}, false }) && !c.known)
}

func TestProgramPlaybackAndRecovery(t *testing.T) {
	n := envTest(t)
	var sends int
	send := func(url string, endless bool) bool {
		if url == "" {
			return true
		}
		resp, err := localClient.Get(url)
		mustOK(t, err)
		defer resp.Body.Close()
		g, err := gif.DecodeAll(resp.Body)
		mustOK(t, err)
		expect(t, g.Config.Width == 25 && g.Config.Height == 16)
		sends++
		return true
	}
	s := newStudioOutput(n.dir, send)
	s.clock = testProgram(t).loop()
	p := s.clock.program
	now := time.Now()
	step := func(dt time.Duration, scene string, count int) {
		t.Helper()
		now = now.Add(dt)
		if !s.updateProgram(now) || p.active != scene || sends != count {
			t.Fatalf("scene=%s sends=%d want %s/%d", p.active, sends, scene, count)
		}
	}
	step(0, "clock", 1)
	p.playing = true
	step(time.Second, "music", 2)
	p.event("listening", now)
	step(time.Millisecond, "listening", 3)
	s.readFront = func() (frontMask, bool) { return frontMask{}, true }
	step(220*time.Millisecond, "listening", 3)
	expect(t, !p.listeningOverlay())
	step(130*time.Millisecond, "listening", 3)
	step(2200*time.Millisecond, "listening", 3)
	overlay := func(follow bool) {
		t.Helper()
		raw := s.statusFor(true, "live").Data
		var v struct {
			Overlay  string
			FollowUp bool `json:"follow_up"`
			Clip     *led.Clip
			Changes  []change
		}
		mustOK(t, json.Unmarshal(raw, &v))
		expect(t, v.Overlay == "listening" && v.Clip == nil && v.FollowUp == follow)
		last := v.Changes[len(v.Changes)-1]
		expect(t, last.Scene == "listening" && last.FollowUp == follow && last.Fetched && last.MatrixMatch != nil && !*last.MatrixMatch)
	}
	overlay(false)
	p.event("thinking", now)
	step(10*time.Millisecond, "thinking", 4)
	step(220*time.Millisecond, "thinking", 4)
	step(130*time.Millisecond, "thinking", 5)
	expect(t, len(s.history) == 4 && !p.listeningOverlay())
	p.event("speaking", now)
	step(80*time.Millisecond, "speaking", 6)
	p.event("listening", now)
	step(10*time.Millisecond, "listening", 7)
	step(220*time.Millisecond, "listening", 7)
	step(130*time.Millisecond, "listening", 7)
	step(4600*time.Millisecond, "listening", 7)
	overlay(true)
	p.event("idle", now)
	step(time.Millisecond, "music", 8)
	expect(t, !p.followUp && !p.listeningOverlay())
	var m frontMask
	m[1] = 4 // music is slot ten
	s.readFront = func() (frontMask, bool) { return m, true }
	step(400*time.Millisecond, "music", 8)
	expect(t, p.check.match)
	last := s.history[len(s.history)-1]
	expect(t, last.MatrixMatch != nil && *last.MatrixMatch)
	s.disconnect()
	step(time.Second, "music", 8)
	p.playing = false
	step(3*time.Second, "clock", 9)
	s.readFront = nil
	step(48*time.Second, "clock", 10)
	s.current.server.Close()
}

func TestProgramFailedSendDoesNotDelayNextState(t *testing.T) {
	n := envTest(t)
	calls := 0
	s := newStudioOutput(n.dir, func(url string, endless bool) bool {
		calls++
		return calls != 1
	})
	s.clock = testProgram(t).loop()
	now := time.Now()
	s.clock.program.event("listening", now)
	expect(t, !s.updateProgram(now))
	expect(t, !s.updateProgram(now.Add(50*time.Millisecond)) && calls == 1)
	s.clock.program.event("thinking", now.Add(60*time.Millisecond))
	expect(t, s.updateProgram(now.Add(60*time.Millisecond)) && calls == 2)
	expect(t, s.clock.program.active == "thinking" && s.reason == "")
	s.current.server.Close()
}

func TestProgramHTTPResumeAndStop(t *testing.T) {
	n := envTest(t)
	a := signIn(t, hubTest(t, n).handle)
	send := func(url string, endless bool) bool {
		if url == "" {
			return true
		}
		resp, err := localClient.Get(url)
		if err != nil {
			return false
		}
		defer resp.Body.Close()
		_, err = io.Copy(io.Discard, resp.Body)
		return err == nil
	}
	s := newStudioOutput(n.dir, send)
	n.led = s
	var events = make(chan string, 10)
	watch := func(ctx context.Context, out chan<- string) {
		for {
			select {
			case <-ctx.Done():
				return
			case state := <-events:
				out <- state
			}
		}
	}
	s.watch = watch
	v := testProgram(t)
	q := Request{Op: "studio-program", Data: packedCompact(v), Confirm: "studio-program"}
	a.want(200, "POST", "/api/run", packedCompact(q))
	check := func(scene string) {
		t.Helper()
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			status := s.handle(Request{Op: "studio-status", Rev: "live"})
			var x struct {
				Active, Clock, Fetched bool
				Auto, Theme, Revision  string
			}
			mustOK(t, json.Unmarshal(status.Data, &x))
			if x.Auto == scene && x.Active && x.Clock == (scene == "clock") && x.Fetched && x.Theme == v.Theme && len(x.Revision) == 64 {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("timed out: %s", scene)
	}
	check("clock")
	s.disconnect()
	for _, state := range []string{"listening", "thinking", "speaking", "idle"} {
		events <- state
		if state == "idle" {
			check("clock")
		} else {
			check(state)
		}
	}
	s.mu.Lock()
	s.clock.cancel()
	s.current.server.Close()
	s.mu.Unlock()
	s = newStudioOutput(n.dir, send)
	n.led = s
	s.watch = watch
	s.tick(time.Now())
	check("clock")
	a.want(200, "POST", "/api/run", packedCompact(Request{Op: "studio-stop", Confirm: "studio-stop"}))
	s.tick(time.Now().Add(time.Second))
	_, err := os.Stat(s.profile)
	expect(t, os.IsNotExist(err) && s.clock == nil && !s.pending)
}

func TestClockMedia(t *testing.T) {
	const pause = "    package=com.spotify.tv.android\n  state=PlaybackState {state=2}\n"
	const playing = "    package=com.yandex.io.sdk\n  state=PlaybackState {state=3}\n  metadata: size=3, description=ABC, XYZ\n"
	for _, s := range []string{playing, pause + playing, playing + pause, strings.Replace(playing, "com.yandex.io.sdk", "com.spotify.tv.android", 1)} {
		on, title := clockMedia(s, true)
		expect(t, on && title == "ABC")
		on, title = clockMedia(s, false)
		expect(t, on && title == "")
	}
	for _, s := range []string{"", pause, strings.Replace(playing, "com.yandex.io.sdk", "other", 1), pause + "    package=other\nstate=PlaybackState {state=3}"} {
		on, title := clockMedia(s, true)
		expect(t, !on && title == "")
	}
}

func TestWeatherWMO(t *testing.T) {
	codes := []int{0, 1, 2, 3, 45, 48, 51, 53, 55, 56, 57, 61, 63, 65, 66, 67, 71, 73, 75, 77, 80, 81, 82, 85, 86, 95, 96, 97, 99}
	seen := map[[5]byte]bool{}
	now := time.Now()
	d := testProgram(t).Dial
	d.Widgets = []string{"temp"}
	base := fmt.Sprintf(`{"current":{"time":%d,"temperature_2m":-25,"weather_code":%%d,"is_day":%%d},"current_units":{"temperature_2m":"°C","time":"unixtime","weather_code":"wmo code"}}`, now.Unix())
	for _, code := range codes {
		w := parseTemperature([]byte(fmt.Sprintf(base, code, 1)), now)
		if w == nil || w.icon() == ([5]byte{}) || seen[w.icon()] {
			t.Fatal(code)
		}
		seen[w.icon()] = true
		in := studio.DialInput{Temperature: &w.Temp, Expires: w.expiry()}
		raw := d.Frame(now.In(msk), in)
		in.Weather = w.icon()
		shown := d.Frame(now.In(msk), in)
		if !bytes.Equal(raw[:275], shown[:275]) || bytes.Equal(raw[275:], shown[275:]) {
			t.Fatal("overlap", code)
		}
		if code < 3 {
			w.Day = false
			expect(t, !seen[w.icon()])
		}
	}
	for _, pair := range [][2]int{{4, 1}, {-1, 1}, {98, 1}, {99, 2}} {
		expect(t, parseTemperature([]byte(fmt.Sprintf(base, pair[0], pair[1])), now) == nil)
	}
}
