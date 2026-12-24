package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"jarvis-router/internal/options"
	"jarvis-router/internal/providers"
)

func configured(t *testing.T, steps ...scripted) (*App, *[]providers.Request, options.Config, func(options.Config), string) {
	t.Helper()
	a, seen := makeApp(t, steps...)
	a.cfg.PrimaryModel = "GigaChat-2-Pro"
	dir := t.TempDir()
	if e := os.Chmod(dir, 0700); e != nil {
		t.Fatal(e)
	}
	b, e := os.ReadFile("internal/options/testdata/v1.json")
	if e != nil {
		t.Fatal(e)
	}
	c, e := options.Parse(b, options.Green)
	if e != nil {
		t.Fatal(e)
	}
	a.settings = options.New(dir, options.All)
	store := func(c options.Config) {
		b, e := json.Marshal(c)
		if e != nil {
			t.Fatal(e)
		}
		if e = options.Save(dir, b, options.All); e != nil {
			t.Fatal(e)
		}
	}
	store(c)
	return a, seen, c, store, dir
}
func TestOptionsGuestMirrorRestore(t *testing.T) {
	a, seen, c, store, dir := configured(t, scripted{answer: "Обычный ответ."}, scripted{answer: "Согласен."}, scripted{issue: "moderation", moderated: true}, scripted{answer: "Блядь, зависло."}, scripted{answer: "Можно проверить память."}, scripted{answer: "Уже лучше."})
	a.cfg.ProfanityStickyTurns = 3
	statefile := filepath.Join(a.persona.dir, stateName)
	b, _ := os.ReadFile(statefile)
	var st voiceState
	if json.Unmarshal(b, &st) != nil {
		t.Fatal("state")
	}
	st.Jokes = []string{"тестоваяшутка"}
	st.Openings = []string{"тестовыйзачин"}
	st.Projects = []string{"тестовыйпроект"}
	b, _ = json.Marshal(st)
	if e := os.WriteFile(statefile, b, 0600); e != nil {
		t.Fatal(e)
	}
	q := "Блядь, завис сервер."
	normal := a.answer(context.Background(), q, false)
	if !normal.mirrored || !normal.matched || normal.provider != "gigachat" || normal.model != "GigaChat-2-Pro" || !strings.Contains((*seen)[0].System, mirrorInstruction) {
		t.Fatal("mirror normal")
	}
	c.Guest.Enabled = true
	store(c)
	a.cfg.RouteProfanityToThink = true
	rc, body, logs := runHandler(t, a, payload("", q, true))
	if rc != 200 || !strings.Contains(body, "Согласен.") || strings.Contains(logs, q) || strings.Contains(logs, "Согласен.") || strings.Contains(logs, "mirror_active=true") {
		t.Fatal("guest SSE")
	}
	saved, e := os.ReadFile(statefile)
	if e != nil || !bytes.Equal(saved, b) {
		t.Error("guest persisted")
	}
	req := (*seen)[1]
	if req.Provider != providers.Primary || !strings.Contains(req.System, `"profanity":"off"`) || !strings.Contains(req.System, "Гостевой режим") || strings.Contains(req.System, mirrorInstruction) || strings.Contains(req.System, "тестов") {
		t.Error("guest prompt")
	}
	denied := a.answer(context.Background(), q, false)
	if denied.fallback || denied.mirrored || denied.matched || denied.calls != 1 || denied.reply.Text != refused || denied.provider != providers.Primary {
		t.Fatal("guest refusal")
	}
	if e := os.WriteFile(filepath.Join(dir, options.Name), []byte("{"), 0600); e != nil {
		t.Fatal(e)
	}
	bad := a.answer(context.Background(), q, false)
	if bad.valid || bad.issue != "guest_filter" || containsProfanity(bad.reply.Text) || bad.matched {
		t.Error("bad hot edit disabled guest")
	}
	a.cfg.RouteProfanityToThink = false
	c.Guest.Enabled = false
	store(c)
	clean := a.answer(context.Background(), "В чём дело?", false)
	if clean.matched || clean.mirrored || clean.skipMemory {
		t.Error("sticky carried across guest")
	}
	again := a.answer(context.Background(), q, false)
	if !again.mirrored || !again.matched || again.fallback {
		t.Error("mirror not restored")
	}
	t.Log("normal=mirror guest=off moderation_fallback=0 sticky_cleared=true restored=mirror guest_state_writes=0")
}
func TestOptionsColdFailure(t *testing.T) {
	a, _, _, _, dir := configured(t, scripted{answer: "Спокойно."})
	if e := os.WriteFile(filepath.Join(dir, options.Name), []byte("{"), 0600); e != nil {
		t.Fatal(e)
	}
	v := a.answer(context.Background(), "Блядь, сервер упал.", false)
	if !v.valid || v.matched || v.mirrored || !v.skipMemory || v.calls != 1 {
		t.Error("cold fallback")
	}
}
func TestOptionsDirectThinkAndDictionary(t *testing.T) {
	a, seen, c, store, _ := configured(t, scripted{answer: "**Spotify** и Piper!"}, scripted{answer: "Piper."}, scripted{answer: "Piper."})
	c.Guest.Enabled = true
	c.Macros.Enabled = true
	c.Pronunciation.Enabled = true
	c.Speech.Enabled = true
	store(c)
	v := a.answer(context.Background(), "Джарвис, подумай, проверка связи", false)
	if v.route != "think" || !v.stripped || v.calls != 1 || len(*seen) != 1 || v.reply.Text != "Спотифай и Пайпер!" || v.beforeDictionary != "Spotify и Piper!" || v.model != providers.DeepModel {
		t.Fatal("direct think")
	}
	q := (*seen)[0]
	if q.Question != "проверка связи" || q.Provider != providers.Think || !strings.Contains(q.System, "Гостевой режим") || !strings.Contains(q.System, "Ответь кратко") {
		t.Error("trigger/guest")
	}
	c.Pronunciation.Words[1].To = "блядь"
	store(c)
	if a.answer(context.Background(), "Расскажи о синтезе", false).reply.Text != "Piper." {
		t.Error("unsafe dictionary")
	}
	c.Guest.Enabled = false
	c.Pronunciation.Enabled = false
	store(c)
	if a.answer(context.Background(), "Расскажи о синтезе", false).reply.Text != "Piper." {
		t.Error("flag")
	}
	t.Log("think=polza direct=1 stripped=true dictionary=safe")
}
func TestOptionsMacroPriority(t *testing.T) {
	a, seen, c, store, _ := configured(t, scripted{answer: "Так принято."})
	c.Macros.Enabled = true
	c.Greeting.Enabled = true
	store(c)
	for _, p := range []string{"Джарвис, проверка связи!", "поприветствуй гостей"} {
		for _, stream := range []bool{false, true} {
			code, body, logs := runHandler(t, a, payload("", p, stream))
			if code != 200 || strings.Contains(logs, p) || !strings.Contains(logs, "route=local_macro") || !strings.Contains(logs, "api_calls=0") || strings.Contains(body, "error") || len(*seen) != 0 {
				t.Fatal("local macro")
			}
		}
	}
	// Deliberately unknown local token. The protected marker cannot fall through to macros.
	code, _, logs := runHandler(t, a, payload(MarkerLocalExec, "проверка связи", false))
	if code != 200 || !strings.Contains(logs, "route=local_exec ") || len(*seen) != 0 {
		t.Error("local priority")
	}
	if v := a.answer(context.Background(), "Что значит проверка связи?", false); v.provider != providers.Primary || v.calls != 1 {
		t.Error("question")
	}
	t.Log("local_macro api_calls=0 json=true sse=true marker_priority=true")
}
func TestOptionsClockAndPriority(t *testing.T) {
	_, _, c, _, _ := configured(t)
	t0 := time.Date(2026, 12, 23, 20, 0, 0, 0, time.UTC)
	if voiceStyle(c, t0) != "" {
		t.Fatal("not inert")
	}
	c.Night.Enabled = true
	c.Speech.Enabled = true
	c.Speech.Style = "detailed"
	c.Guest.Enabled = true
	night := voiceStyle(c, t0)
	day := voiceStyle(c, t0.Add(12*time.Hour))
	if !strings.Contains(night, "Ночной режим") || strings.Contains(night, "четырёх") || !strings.Contains(day, "четырёх") || !strings.Contains(day, "Гостевой") || !strings.Contains(night, "Гостевой") {
		t.Error("priority")
	}
}
func TestOptionsNormalModeration(t *testing.T) {
	a, seen, c, store, _ := configured(t, scripted{issue: "moderation", moderated: true}, scripted{answer: "Проверим."})
	c.Speech.Enabled = true
	store(c)
	v := a.answer(context.Background(), "Сервер, блядь, завис.", false)
	if !v.fallback || v.calls != 2 || !v.mirrored || (*seen)[0].Model != "GigaChat-2-Pro" || (*seen)[1].Model != providers.DeepModel || !v.valid {
		t.Fatal("moderation regression")
	}
	t.Log("normal moderation gigachat -> polza only, mock_calls=2")
}
