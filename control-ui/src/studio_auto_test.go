package main

import (
	"bytes"
	"context"
	"encoding/json"
	"image/gif"
	"jarviscontrol/led"
	"net/http"
	"testing"
	"time"
)

func TestAliceStates(t *testing.T) {
	for in, want := range map[string]string{"LISTENING": "listening", "BUSY": "thinking", "SPEAKING": "speaking", "IDLE": "idle", "NOT_SPEAKING": "", "IDLE extra": ""} {
		if aliceEvent("[alice_state_machine.cpp:423] onAliceStateChanged: "+in) != want {
			t.Fatal(in)
		}
	}
	if aliceEvent("other] onAliceStateChanged: BUSY") != "" {
		t.Fatal("source")
	}
	for _, v := range []struct{ raw, state string }{
		{"BUSY, id=1", "thinking"}, {"SPEAKING, id=2, stage=3", "speaking"},
		{"NOT_SPEAKING, id=2", ""}, {"IDLE extra, id=2", ""},
	} {
		if aliceEvent("[alice_state_machine.cpp:423] onAliceStateChanged: "+v.raw) != v.state {
			t.Fatal(v.state)
		}
	}
}

func TestTimerStorage(t *testing.T) {
	now := time.Unix(110, 0)
	for _, c := range []struct {
		p      []byte
		on, ok bool
	}{
		{nil, false, true}, {[]byte{26, 2, 8, 1}, false, true},
		{[]byte{34, 4, 16, 100, 24, 30}, true, true},
		{[]byte{34, 4, 16, 100, 24, 10}, false, true},
		{[]byte{34, 6, 16, 100, 24, 30, 48, 1}, false, true},
		{[]byte{34, 6, 16, 100, 24, 30, 88, 1}, false, true},
		{[]byte{34, 2, 48, 1, 34, 2, 40, 1}, true, true},
		{[]byte{34, 5, 24, 1}, false, false}, {[]byte{34, 1, 16}, false, false},
	} {
		on, ok := timerRunning(c.p, now)
		if on != c.on || ok != c.ok {
			t.Fatal(c.p, on, ok)
		}
	}
}

func TestAutoStudio(t *testing.T) {
	n := envTest(t)
	h := hubTest(t, n)
	a := signIn(t, h.handle)
	calls := 0
	s := newStudioOutput(n.dir, func(url string, endless bool) bool {
		if url == "" {
			return true
		}
		calls++
		r, e := localClient.Get(url)
		if e != nil {
			return false
		}
		r.Body.Close()
		return r.StatusCode == http.StatusOK
	})
	n.led = s
	exited := make(chan struct{})
	s.watch = func(ctx context.Context, ch chan<- string) { <-ctx.Done(); close(exited) }
	data := map[string]json.RawMessage{}
	q := Request{Op: "studio-auto", Confirm: "studio-auto"}
	for _, name := range reactions {
		data[name] = screenCmd().Data
	}
	q.Data = packedCompact(data)
	a.want(200, "POST", "/api/run", packedCompact(q))
	s.mu.Lock()
	loop := s.auto
	s.mu.Unlock()
	if loop == nil {
		t.Fatal("no loop")
	}
	for _, state := range []string{"listening", "listening", "thinking", "speaking", "idle"} {
		if !s.switchScene(loop, state, 60, true) {
			t.Fatal(state)
		}
	}
	s.mu.Lock()
	if loop.active != "timer" || calls != 5 {
		t.Error(loop.active, calls)
	}
	s.mu.Unlock()
	delete(data, "speaking")
	data["other"] = screenCmd().Data
	q.Data = packedCompact(data)
	if h.handle(q).OK || n.handle(q).OK {
		t.Fatal("unknown scene")
	}
	if !n.handle(screenCmd()).OK || s.switchScene(loop, "thinking", -1, true) {
		t.Fatal("manual override")
	}
	select {
	case <-exited:
	case <-time.After(time.Second):
		t.Fatal("reader not stopped")
	}
	s.disconnect()
}

func TestAutoReplay(t *testing.T) {
	events := make(chan string)
	s := newStudioOutput(envTest(t).dir, func(url string, endless bool) bool { return true })
	s.watch = func(ctx context.Context, ch chan<- string) {
		for {
			select {
			case <-ctx.Done():
				return
			case state := <-events:
				select {
				case ch <- state:
				case <-ctx.Done():
					return
				}
			}
		}
	}
	data := map[string]json.RawMessage{}
	for _, name := range reactions {
		data[name] = screenCmd().Data
	}
	if !s.handle(Request{Op: "studio-auto", Confirm: "studio-auto", Data: packedCompact(data)}).OK {
		t.Fatal("start")
	}
	for _, want := range []string{"listening", "thinking", "speaking", "idle"} {
		select {
		case events <- want:
		case <-time.After(time.Second):
			t.Fatal("missing reader")
		}
		deadline := time.Now().Add(time.Second)
		for {
			var status struct{ Auto string }
			mustOK(t, json.Unmarshal(s.handle(Request{Op: "studio-status"}).Data, &status))
			if status.Auto == want {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal(want, status.Auto)
			}
			time.Sleep(time.Millisecond)
		}
	}
	if !s.handle(Request{Op: "studio-stop", Confirm: "studio-stop"}).OK {
		t.Fatal("stop")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.auto != nil || !s.reset {
		t.Fatal("still active")
	}
	s.current.server.Close()
}

func TestCountdown(t *testing.T) {
	now := time.Unix(110, 0)
	left, valid := timerSeconds([]byte{34, 4, 16, 100, 24, 30, 34, 4, 16, 102, 24, 20}, now)
	if !valid || left != 12 {
		t.Fatal(left)
	}
	var c led.Clip
	mustOK(t, json.Unmarshal(screenCmd().Data, &c))
	for _, n := range []int{0, 1, 60, 120, 6000} {
		b, e := countdown(c, n)
		mustOK(t, e)
		g, e := gif.DecodeAll(bytes.NewReader(b))
		mustOK(t, e)
		if len(g.Image) != min(n+1, 30)*2 {
			t.Fatal(n)
		}
		for i, f := range g.Image {
			if g.Delay[i] != 50 || f.Pix[0] != 255 || f.Pix[287] != 255 || f.Pix[337] != 255 {
				t.Fatal("mask")
			}
			if i >= 2 && n < 6000 && i%2 == 0 && bytes.Equal(f.Pix[250:], g.Image[i-2].Pix[250:]) {
				t.Fatal("frozen")
			}
		}
	}
}
