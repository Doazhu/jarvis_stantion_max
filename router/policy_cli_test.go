package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"jarvis-router/internal/options"
)

func TestSwitchVoicePolicy(t *testing.T) {
	a, seen, _, _, dir := configured(t, scripted{answer: "Первый."}, scripted{answer: "Второй."}, scripted{answer: "Третий."})
	mux := a.mux()
	check := func(method, want string, expected bool) {
		t.Helper()
		req := httptest.NewRequest(method, "/healthz", nil)
		if want != "" {
			req.Header.Set("X-Jarvis-Options-Check", want)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		if w.Code != 200 || w.Body.String() != "ok\n" || (w.Header().Get("X-Jarvis-Options-Loaded") == "yes") != expected {
			t.Fatal("health changed")
		}
		for _, v := range w.Header() {
			for _, x := range v {
				if len(want) > 0 && strings.Contains(x, want) {
					t.Fatal("digest leaked")
				}
			}
		}
	}
	var prev string
	for n, on := range []bool{false, true, false} {
		x := "off"
		if on {
			x = "on"
		}
		var out bytes.Buffer
		if e := optionsCommand(dir, options.All, "set", []string{"guest", x}, nil, &out); e != nil {
			t.Fatal(e)
		}
		var m struct {
			SHA    string          `json:"sha256"`
			Mirror bool            `json:"mirror_probe"`
			Probe  string          `json:"effective_probe_profanity"`
			N      int             `json:"api_calls"`
			Flags  map[string]bool `json:"flags"`
		}
		if json.Unmarshal(out.Bytes(), &m) != nil || m.Mirror == on || m.N != 0 || (m.Probe == "off") != on || len(m.SHA) != 64 || len(m.Flags) != 6 || m.Flags["guest"] != on || strings.Contains(out.String(), "Блядь") {
			t.Fatal("wrong probe")
		}
		for k, v := range m.Flags {
			if k != "guest" && v {
				t.Fatal("unrelated flag")
			}
		}
		check(http.MethodGet, "", false)
		check(http.MethodGet, m.SHA, false)
		check(http.MethodHead, prev, false)
		check(http.MethodHead, m.SHA, true)
		if len(*seen) != n {
			t.Fatal("unexpected api call from check")
		}
		r := a.answer(context.Background(), "Сервер, блядь, завис?", false)
		if r.mirrored == on || r.skipMemory != on || !r.valid {
			t.Fatal("effective state")
		}
		prev = m.SHA
	}
	t.Log("guest=false/true/false hot_reload=pass api_calls_during_cli_and_health=0 other_flags=0")
}
func TestApprovedSwitches(t *testing.T) {
	_, _, _, _, d := configured(t)
	run := func(op string, args []string, b []byte, scope options.Scope) error {
		var buf bytes.Buffer
		return optionsCommand(d, scope, op, args, bytes.NewReader(b), &buf)
	}
	s := options.New(d, options.All)
	for _, k := range []string{"guest", "night", "speech", "greeting", "pronunciation", "macros"} {
		if run("set", []string{k, "on"}, nil, options.Green) == nil {
			t.Fatal("green escalation")
		}
		if run("set", []string{k, "on"}, nil, options.All) != nil {
			t.Fatal(k)
		}
	}
	cfg, _, e := s.Snapshot()
	if e != nil || !cfg.Guest.Enabled || !cfg.Night.Enabled || !cfg.Speech.Enabled || !cfg.Greeting.Enabled || !cfg.Pronunciation.Enabled || !cfg.Macros.Enabled {
		t.Fatal("approved flags")
	}
	if run("status", nil, nil, options.All) != nil {
		t.Fatal("status")
	}
	previous, e := os.ReadFile(filepath.Join(d, options.Name))
	if e != nil {
		t.Fatal(e)
	}
	if run("validate", nil, previous, options.All) != nil {
		t.Error("validate")
	}
	if run("save", nil, previous, options.All) != nil {
		t.Error("save")
	}
	for _, bad := range [][]string{{}, {"guest"}, {"guest", "true"}, {"system", "on"}, {"guest", "on", "extra"}} {
		if run("set", bad, nil, options.All) == nil {
			t.Fatal("invalid option")
		}
	}
	if run("save", nil, []byte("{"), options.All) == nil {
		t.Fatal("corrupt")
	}
	now, _ := os.ReadFile(filepath.Join(d, options.Name))
	if !bytes.Equal(previous, now) {
		t.Fatal("bad write")
	}
}
func TestPreviewExportRoundtrip(t *testing.T) {
	b, e := os.ReadFile("internal/options/testdata/v1.json")
	if e != nil {
		t.Fatal(e)
	}
	d := t.TempDir()
	if e = os.Chmod(d, 0700); e != nil {
		t.Fatal(e)
	}
	if e = options.Save(d, b, options.All); e != nil {
		t.Fatal(e)
	}
	for _, v := range []string{"on", "off"} {
		var buf bytes.Buffer
		if e := optionsCommand(d, options.All, "set", []string{"guest", v}, nil, &buf); e != nil {
			t.Fatal(e)
		}
	}
	after, _ := os.ReadFile(filepath.Join(d, options.Name))
	if !bytes.Equal(after, b) {
		t.Error("edited unrelated fields")
	}
}
func TestUnchangedPersonaPrompt(t *testing.T) {
	a, _, c, _, _ := configured(t)
	for i := 0; i < 60; i++ {
		normal := a.persona.turnForAudience("проверить", 0, false)
		guest := a.persona.turnForAudience("проверить", 0, true)
		for _, stage := range []string{"primary", "think"} {
			if strings.Contains(normal.prompt(stage), "Гостевой режим") || voiceStyle(c, time.Now()) != "" {
				t.Fatal("disabled flags leaked")
			}
			if strings.Contains(guest.prompt(stage), `"turn_hint":`) || strings.Contains(guest.prompt(stage), hints[guest.hint]) || guest.matched || guest.mirror {
				t.Fatal("hint leaked")
			}
		}
	}
}
func TestScopeBuild(t *testing.T) {
	if os.Getenv("CHECK_VOICE_BUILD") == "1" && options.BuildScope() != options.All {
		t.Fatal("missing approved build mode")
	}
	t.Logf("build=%s", fmt.Sprint(options.BuildScope()))
}
