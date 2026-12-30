package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image/gif"
	"os"
	"strings"
	"testing"
	"time"

	"jarviscontrol/studio"
)

func dialCmd() Request {
	d := studio.Dial{Clock: studio.Clock{Font: "large", Hours: 24, Colon: "breathe"}, Widgets: []string{"date", "weekday", "temp"}, RotateS: 5, Text: studio.Text{Speed: 45}, Screen: studio.Screen{Brightness: 90, NightMax: 15, Schedule: studio.Schedule{Enabled: true, Start: "23:00", End: "07:00"}}}
	return Request{Op: "studio-clock", Confirm: "studio-clock", Data: packedCompact(d)}
}

func TestDialGIF(t *testing.T) {
	d, ok := parseDial(dialCmd().Data)
	expect(t, ok)
	at := time.Date(2026, 12, 31, 20, 59, 58, 0, time.UTC)
	for _, colon := range []string{"steady", "blink", "breathe"} {
		d.Clock.Colon = colon
		b, err := dialGIF(d, at, studio.DialInput{})
		mustOK(t, err)
		g, err := gif.DecodeAll(bytes.NewReader(b))
		mustOK(t, err)
		expect(t, g.LoopCount == -1 && len(g.Image) > 1 && len(g.Image) <= 300)
		elapsed := 0
		for i, delay := range g.Delay {
			expect(t, delay > 0 && delay <= 1000)
			for dt := 0; dt < delay; dt += 20 {
				want := d.Frame(at.In(msk).Add(time.Duration(elapsed+dt)*10*time.Millisecond), studio.DialInput{})
				expect(t, bytes.Equal(want[:], g.Image[i].Pix))
			}
			elapsed += delay
		}
		expect(t, time.Duration(elapsed)*10*time.Millisecond == dialDuration)
	}
}

func TestDialHTTPRefreshRestartStop(t *testing.T) {
	n := envTest(t)
	h := hubTest(t, n)
	a := signIn(t, h.handle)
	var clocks, stops, scenes int
	send := func(url string, endless bool) bool {
		if url == "" {
			return true
		}
		resp, err := localClient.Get(url)
		mustOK(t, err)
		defer resp.Body.Close()
		g, err := gif.DecodeAll(resp.Body)
		mustOK(t, err)
		if endless {
			scenes++
		} else if len(g.Image) == 2 && g.Delay[0] == 5 {
			stops++
		} else {
			clocks++
		}
		return true
	}
	n.led = newStudioOutput(n.dir, send)
	q := dialCmd()
	a.want(400, "POST", "/api/run", packedCompact(Request{Op: q.Op, Data: q.Data}))
	for _, bad := range []string{strings.Replace(string(q.Data), "large", "wrong", 1), strings.Replace(string(q.Data), "90", "101", 1), strings.Replace(string(q.Data), "[", "[\"temp\",", 1), strings.Replace(string(q.Data), "{", "{\"url\":\"x\",", 1), "{}"} {
		cmd := q
		cmd.Data = json.RawMessage(bad)
		expect(t, !h.handle(cmd).OK && !n.handle(cmd).OK)
	}
	expect(t, clocks == 0)
	a.want(200, "POST", "/api/run", packedCompact(q))
	now := n.led.clock.sent
	s := n.led
	expect(t, clocks == 1 && s.current.fetched())
	_, err := safeRead(s.profile, dialLimit, 0600)
	mustOK(t, err)
	r := h.handle(Request{Op: "studio-status", Rev: "live"})
	var view struct {
		Clock, Active, Fetched bool
		Revision               string
		Clip                   struct{ Frames []string }
	}
	mustOK(t, json.Unmarshal(r.Data, &view))
	expect(t, r.OK && view.Clock && view.Active && view.Fetched && len(view.Clip.Frames) > 1 && len(view.Revision) == 64)
	r = h.handle(Request{Op: "studio-status", Rev: view.Revision})
	expect(t, r.OK && !bytes.Contains(r.Data, []byte(`"clip"`)))
	s.disconnect()
	s.tick(now.Add(dialRenew - time.Second))
	expect(t, clocks == 1 && stops == 0)
	s.tick(now.Add(dialRenew))
	expect(t, clocks == 2 && stops == 0)
	s.tick(now.Add(-time.Minute))
	expect(t, clocks == 3)
	s.current.server.Close()
	s = newStudioOutput(n.dir, send)
	n.led = s
	s.tick(now.Add(time.Minute))
	expect(t, clocks == 4 && s.clock != nil)
	a.want(200, "POST", "/api/run", packedCompact(Request{Op: "studio-stop", Confirm: "studio-stop"}))
	s.tick(now.Add(2 * time.Minute))
	_, err = os.Stat(s.profile)
	expect(t, os.IsNotExist(err) && !s.pending && s.current == nil && s.clock == nil && stops == 1)
	s = newStudioOutput(n.dir, send)
	s.tick(now.Add(3 * time.Minute))
	expect(t, s.clock == nil && clocks == 4)
	expect(t, s.handle(q).OK && s.handle(screenCmd()).OK && s.clock == nil)
	s.tick(now.Add(4 * time.Minute))
	_, err = os.Stat(s.profile)
	expect(t, os.IsNotExist(err) && clocks == 5 && scenes == 1)
	s.disconnect()
}

func TestDialNoDownload(t *testing.T) {
	n := envTest(t)
	s := newStudioOutput(n.dir, func(string, bool) bool { return true })
	expect(t, s.handle(dialCmd()).OK)
	s.tick(time.Now().Add(20 * time.Second))
	_, err := os.Stat(s.profile)
	expect(t, s.reason == noDownload && s.reset && s.clock == nil && os.IsNotExist(err))
	s.current.server.Close()
}

func TestDialResumesAfterVoice(t *testing.T) {
	n := envTest(t)
	draws := 0
	s := newStudioOutput(n.dir, func(url string, endless bool) bool {
		if url == "" {
			return true
		}
		draws++
		resp, err := localClient.Get(url)
		mustOK(t, err)
		defer resp.Body.Close()
		_, err = gif.DecodeAll(resp.Body)
		mustOK(t, err)
		return true
	})
	exited := make(chan struct{})
	s.watch = func(ctx context.Context, events chan<- string) { <-ctx.Done(); close(exited) }
	expect(t, s.handle(dialCmd()).OK)
	l := s.clock
	now := l.sent
	l.events <- "listening"
	s.tick(now.Add(time.Second))
	interrupted := s.handle(Request{Op: "studio-status", Rev: "live"})
	expect(t, bytes.Contains(interrupted.Data, []byte(`"overlay":"listening"`)) && !bytes.Contains(interrupted.Data, []byte(`"clip"`)))
	l.events <- "thinking"
	l.events <- "speaking"
	l.dirty = true
	s.tick(now.Add(dialRenew))
	expect(t, l.overlay == "speaking" && draws == 1)
	l.events <- "idle"
	s.tick(now.Add(dialRenew + time.Second))
	expect(t, l.overlay == "" && draws == 2 && s.current.fetched())
	l.events <- "idle"
	s.tick(now.Add(dialRenew + 2*time.Second))
	expect(t, draws == 2)
	l.events <- "listening"
	l.events <- "idle"
	s.tick(now.Add(dialRenew + 3*time.Second))
	expect(t, draws == 3)
	l.events <- "listening"
	s.tick(now.Add(time.Minute))
	s.tick(now.Add(3 * time.Minute))
	expect(t, l.overlay == "" && draws == 4)
	expect(t, s.handle(Request{Op: "studio-stop", Confirm: "studio-stop"}).OK)
	select {
	case <-exited:
	case <-time.After(2 * time.Second):
		t.Fatal("clock observer leaked")
	}
	s.tick(now.Add(4 * time.Minute))
	expect(t, draws == 5 && s.clock == nil)
}

func TestClockWeather(t *testing.T) {
	now := time.Now()
	base := fmt.Sprintf(`{"current":{"time":%d,"weather_code":0,"is_day":1,"temperature_2m":0},"current_units":{"weather_code":"wmo code","temperature_2m":"°C","time":"unixtime"}}`, now.Unix())
	w := parseTemperature([]byte(base), now)
	expect(t, w != nil && w.Temp == 0 && w.fresh(now))
	for _, bad := range []string{strings.Replace(base, "°C", "°F", 1), strings.Replace(base, ":0}", ":null}", 1), strings.Replace(base, ":0}", ":100}", 1), strings.Replace(base, "unixtime", "iso8601", 1), "{}", strings.Repeat(" ", 8193) + base} {
		expect(t, parseTemperature([]byte(bad), now) == nil)
	}
	expect(t, !w.fresh(now.Add(time.Hour)) && !w.fresh(now.Add(-6*time.Minute)))
	expect(t, !(weatherLocation{Latitude: 91}).valid() && !(weatherLocation{Longitude: -181}).valid())
	n := envTest(t)
	h := hubTest(t, n)
	a := signIn(t, h.handle)
	s := newStudioOutput(n.dir, func(string, bool) bool { return true })
	n.led = s
	q := Request{Op: "clock-weather", Confirm: "clock-weather", Data: packedCompact(w)}
	a.want(400, "POST", "/api/run", packedCompact(q))
	expect(t, !h.handle(q).OK && string(n.handle(q).Data) == "false" && s.weather == nil)
	expect(t, s.handle(dialCmd()).OK)
	defer s.current.server.Close()
	expect(t, string(n.handle(q).Data) == "true" && s.weather != nil && s.clock.dirty)
	s.clock.dirty = false
	expect(t, n.handle(q).OK && !s.clock.dirty)
	q.Data = packedCompact(clockWeather{At: now.Unix() - 7200, Temp: 22})
	expect(t, !n.handle(q).OK && s.weather.Temp == 0)
	q.Data = packedCompact(object{"latitude": 1, "longitude": 0})
	expect(t, !n.handle(q).OK)
	r := s.status(true)
	expect(t, bytes.Contains(r.Data, []byte("temp_c")) && !bytes.Contains(r.Data, []byte("latitude")))
}
