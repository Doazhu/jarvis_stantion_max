package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"jarvis-router/internal/volume"
)

type level struct{ value chan int }

func (l level) Ready(context.Context) error { return nil }
func (l level) Get(context.Context) (int, error) {
	v := <-l.value
	l.value <- v
	return v, nil
}
func (l level) Set(_ context.Context, v int) error { <-l.value; l.value <- v; return nil }

func withVolume(t *testing.T, start int, body string) level {
	t.Helper()
	path := t.TempDir() + "/smooth-audio.json"
	if body != "" {
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	l := level{make(chan int, 1)}
	l.value <- start
	old := smooth
	smooth = volume.New(path, l)
	t.Cleanup(func() { smooth.Stop(); smooth = old })
	return l
}

func volumeConfig(t *testing.T, enabled bool) string {
	c := volume.Default()
	c.Enabled, c.RampMS = enabled, 0
	b, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestVolumeSocket(t *testing.T) {
	a, _ := makeApp(t)
	l := withVolume(t, 50, volumeConfig(t, true))
	h := a.panelMux()
	do := func(method, body string) (int, volume.Status) {
		r := httptest.NewRequest(method, "http://control.internal/volume", strings.NewReader(body))
		r.Host = "control.internal"
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		var s volume.Status
		_ = json.Unmarshal(w.Body.Bytes(), &s)
		return w.Code, s
	}
	if code, s := do("GET", ""); code != 200 || !s.Enabled || *s.Index != 50 || s.Steps != 100 {
		t.Fatal(code, s)
	}
	if code, s := do("POST", `{"percent":37,"ramp_ms":0}`); code != 200 || !s.OK || *s.Target != 37 {
		t.Fatal(code, s)
	}
	deadline := time.Now().Add(2 * time.Second)
	for v, _ := l.Get(t.Context()); v != 37 && time.Now().Before(deadline); v, _ = l.Get(t.Context()) {
		time.Sleep(5 * time.Millisecond)
	}
	if v, _ := l.Get(t.Context()); v != 37 {
		t.Fatal("level", v)
	}
	for _, bad := range []string{``, `{}`, `{"percent":101}`, `{"percent":-1}`, `{"percent":5,"delta":1}`, `{"delta":0}`, `{"fade_s":3601}`, `{"percent":5,"ramp_ms":149}`, `{"delta":1,"ramp_ms":200}`, `{"percent":5,"cmd":"id"}`, `{"percent":5}{}`, `{"percent":5.5}`} {
		if code, _ := do("POST", bad); code != http.StatusBadRequest {
			t.Errorf("%s: %d", bad, code)
		}
	}
	withVolume(t, 50, volumeConfig(t, false))
	if code, s := do("POST", `{"percent":37}`); code != 200 || s.OK || s.Error == "" {
		t.Fatal("disabled", code, s)
	}
}

func TestVolumeVoice(t *testing.T) {
	a, seen := makeApp(t, scripted{answer: "Хорошо."})
	withVolume(t, 50, volumeConfig(t, true))
	out := a.answer(t.Context(), "сделай громкость 37", false)
	if out.route != "tool_volume" || out.reply.Text != "Громкость 37 процентов." || !out.skipMemory || len(*seen) != 0 {
		t.Fatalf("%+v", out)
	}
	withVolume(t, 50, "")
	if out = a.answer(t.Context(), "сделай громкость 37", false); out.route == "tool_volume" {
		t.Fatal("no settings file must keep the previous route")
	}
}
