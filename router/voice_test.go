package main

import (
	"bytes"
	"context"
	"encoding/json"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"jarvis-router/internal/options"
	"jarvis-router/internal/providers"
	"jarvis-router/internal/routing"
)

type scripted struct {
	status    int
	answer    string
	issue     string
	moderated bool
}
type mockProvider func(context.Context, providers.Request) providers.Result

func (p mockProvider) Complete(c context.Context, r providers.Request) providers.Result {
	return p(c, r)
}
func makeApp(t *testing.T, steps ...scripted) (*App, *[]providers.Request) {
	t.Helper()
	cfg := defaults()
	cfg.DataDir = t.TempDir()
	a := &App{cfg: cfg, persona: testStore(t), metrics: NewMetrics(cfg), started: time.Now()}
	var seen []providers.Request
	a.client = mockProvider(func(ctx context.Context, r providers.Request) providers.Result {
		limit, ok := ctx.Deadline()
		if !ok || time.Until(limit) > 45*time.Second || (r.Provider == providers.Primary && time.Until(limit) > 10*time.Second) {
			t.Fatal("budget")
		}
		if !providers.ValidModel(r.Provider, r.Model) {
			t.Fatal("unexpected model")
		}
		i := len(seen)
		seen = append(seen, r)
		if i >= len(steps) {
			t.Fatal("unexpected generation")
		}
		step := steps[i]
		if step.status == 0 && step.issue == "" {
			step.status = 200
		}
		return providers.Result{Text: step.answer, Meta: providers.Meta{HTTP: step.status, Issue: step.issue}, Moderated: step.moderated, Input: 12, Output: 4}
	})
	return a, &seen
}
func payload(system, user string, stream bool) map[string]any {
	return map[string]any{"stream": stream, "messages": []any{map[string]string{"role": "system", "content": system}, map[string]string{"role": "user", "content": user}}}
}
func runHandler(t *testing.T, a *App, v map[string]any) (int, string, string) {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var l bytes.Buffer
	before := log.Writer()
	defer log.SetOutput(before)
	log.SetOutput(&l)
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(b))
	w := httptest.NewRecorder()
	a.mux().ServeHTTP(w, req)
	return w.Code, w.Body.String(), l.String()
}
func TestTrigger(t *testing.T) {
	for s, want := range map[string]string{
		"Подумай, почему в Go утекает горутина?": "почему в Go утекает горутина?",
		"  джарвис подумай — ответь":             "ответь", "Джарвис, ПОДУМАЙ!": "", "спроси ИИ": "", "спроси и и, объясни закон ома": "объясни закон ома",
		"Поразмышляй: зачем?": "зачем?", "подумай, -42 или -43": "-42 или -43", "спроси И.И. о плане": "о плане",
		"подумай": "", "спроси ии, почему это важно": "почему это важно",
	} {
		got, matched := routing.StripThink(s)
		if !matched || got != want {
			t.Errorf("trigger mismatch %q", s)
		}
	}
	for _, s := range []string{"ты подумай, зачем", "подумайте", "подумайка", "я хочу спроси ии", "спроси ИИшника", "спроси Ивана", "расскажи, что значит подумай"} {
		if _, ok := routing.StripThink(s); ok {
			t.Errorf("substring match %q", s)
		}
	}
}
func TestRoutingBudgetAndContent(t *testing.T) {
	for _, stream := range []bool{false, true} {
		for _, in := range []string{"подумай, вопрос", "вопрос"} {
			a, seen := makeApp(t, scripted{answer: "[OK] Сэр, **ответ**. *вздыхает* 🙂"})
			p := payload("OLD_PROMPT", in, stream)
			p["model"] = "gpt-5.4"
			p["tools"] = []any{map[string]any{"type": "function"}}
			code, b, l := runHandler(t, a, p)
			if code != 200 || len(*seen) != 1 || !strings.Contains(b, "Сэр, ответ.") || strings.Contains(b, "[OK]") || strings.Contains(b, "**") || strings.Contains(l, "Сэр") || strings.Contains(l, "вопрос") || !strings.Contains(l, "api_calls=1 ") {
				t.Fatal("envelope/logs")
			}
			if stream && (strings.Count(b, "data: ") != 3 || strings.Count(b, "Сэр, ответ.") != 1 || !strings.HasSuffix(b, "data: [DONE]\n\n")) {
				t.Fatal("SSE")
			}
			if !stream && !json.Valid([]byte(b)) {
				t.Fatal("json")
			}
			c := (*seen)[0]
			if c.Question != "вопрос" || strings.Contains(c.System, "OLD_PROMPT") || strings.Contains(c.System, "[ADV]") {
				t.Fatal("prompt")
			}
			if in == "вопрос" {
				if c.Provider != providers.Primary || c.MaxTokens != 220 || c.Temperature != .7 || !strings.Contains(c.System, `"turn_hint"`) {
					t.Fatal("primary")
				}
			} else if c.Provider != providers.Think || c.MaxTokens != 500 || c.Temperature != .35 || strings.Contains(c.System, `"turn_hint"`) || !strings.Contains(c.System, a.persona.advanced.text) || !strings.Contains(l, "trigger_stripped=true") {
				t.Fatal("think")
			}
			if a.persona.snapshot().state.Address != "сэр" {
				t.Fatal("state")
			}
		}
	}
	a, _ := makeApp(t)
	_, b, l := runHandler(t, a, payload("", "Джарвис, подумай!", false))
	if !strings.Contains(l, "api_calls=0") || !strings.Contains(b, "Над чем подумать?") {
		t.Fatal("empty trigger")
	}
}
func TestFailover(t *testing.T) {
	good := scripted{answer: "Запасной ответ."}
	for _, step := range []scripted{
		{status: 429, issue: "rate_limited"}, {status: 500, issue: "http_error"}, {issue: "timeout"}, {issue: "unauthorized"}, {answer: "[ADV] secret-routing"}, {answer: "😄"}, {answer: ""},
	} {
		reason := step.issue
		if reason == "" {
			reason = "no_speech"
		}
		for _, text := range []string{"вопрос", "вопрос, блядь"} {
			a, seen := makeApp(t, step, good)
			_, b, l := runHandler(t, a, payload("old", text, true))
			if len(*seen) != 2 || !strings.Contains(b, "Запасной ответ.") || strings.Contains(b+l, "secret-routing") {
				t.Fatal("no failover")
			}
			for _, want := range []string{"route=primary provider=polza", "api_calls=2", "valid=true", "profanity_fallback=false", "failover=" + reason} {
				if !strings.Contains(l, want) {
					t.Fatal(want, l)
				}
			}
			p, q := (*seen)[0], (*seen)[1]
			if p.Provider != providers.Primary || q.Provider != providers.Think || q.Model != a.cfg.ThinkModel || q.ReasoningEffort != "none" || p.System != q.System || p.Question != q.Question || p.MaxTokens != q.MaxTokens {
				t.Fatal("request changed")
			}
			a, seen = makeApp(t, step)
			a.cfg.FailoverAfterS = 0
			if _, _, l = runHandler(t, a, payload("", text, true)); len(*seen) != 1 || !strings.Contains(l, "valid=false") || !strings.Contains(l, "failover=none") {
				t.Fatal("disabled")
			}
		}
		a, seen := makeApp(t, step, step)
		if _, b, l := runHandler(t, a, payload("", "вопрос", true)); len(*seen) != 2 || !strings.Contains(l, "valid=false") || strings.Contains(b, "глубокий") {
			t.Fatal("both down")
		}
		a, seen = makeApp(t, step)
		if _, _, l := runHandler(t, a, payload("", "подумай, вопрос", true)); len(*seen) != 1 || !strings.Contains(l, "valid=false") {
			t.Fatal("think")
		}
		a, seen = makeApp(t, step)
		if a.answer(context.Background(), "вопрос", true).failover != "none" || len(*seen) != 1 {
			t.Fatal("probe")
		}
		a, seen = makeApp(t, step, good)
		if v := a.summarizeForTool(context.Background(), a.cfg, options.Config{}, "роль", "текст"); !v.Valid || v.Calls != 2 || v.Provider != providers.Think || len(*seen) != 2 {
			t.Fatal("tool")
		}
	}
}
func TestFailoverSilentPrimary(t *testing.T) {
	a, _ := makeApp(t)
	a.cfg.FailoverAfterS = 1
	a.client = mockProvider(func(ctx context.Context, r providers.Request) providers.Result {
		if r.Provider == providers.Primary {
			<-ctx.Done()
			return providers.Result{}
		}
		return providers.Result{Text: "Запасной ответ."}
	})
	start := time.Now()
	v := a.answer(context.Background(), "вопрос", false)
	if d := time.Since(start); !v.valid || v.failover != "timeout" || v.calls != 2 || d < time.Second || d > 2*time.Second {
		t.Fatal(v.failover, v.calls, d)
	}
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(50*time.Millisecond, cancel)
	if v = a.answer(ctx, "вопрос", false); v.calls != 1 || v.valid {
		t.Fatal("paid after cancel")
	}
}
func TestCancelledAndShortDeadline(t *testing.T) {
	a, _ := makeApp(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if a.answer(ctx, "вопрос", false).calls != 0 {
		t.Fatal("called after cancel")
	}
	a.cfg.VoiceBudgetMS = 100
	a.client = mockProvider(func(ctx context.Context, r providers.Request) providers.Result {
		<-ctx.Done()
		return providers.Result{Text: "не показывать", Moderated: true}
	})
	v := a.answer(context.Background(), "почему эта хуйня", false)
	if v.valid || v.fallback || v.calls != 1 || v.issue != "timeout" {
		t.Fatal("deadline")
	}
}
func TestDefaultSettingsAndLocalModels(t *testing.T) {
	a, _ := makeApp(t)
	path := filepath.Join(t.TempDir(), "router.json")
	for _, s := range []string{`null`, `[]`, `"x"`, `123`, ``, `{} {}`, `{"primary_model":"claude-haiku-4-5"}`, `{"think_model":"gpt-5.4"}`, `{"think_reasoning_effort":"auto_anything"}`, `{"voice_budget_ms":45001}`} {
		if os.WriteFile(path, []byte(s), 0600) != nil {
			t.Fatal("write")
		}
		if _, err := loadConfig(path); err == nil {
			t.Fatal("disallowed settings")
		}
	}
	for _, url := range []string{"/v1/models", "/healthz"} {
		w := httptest.NewRecorder()
		a.mux().ServeHTTP(w, httptest.NewRequest("GET", url, nil))
		if w.Code != 200 || strings.Contains(w.Body.String(), "gpt") || strings.Contains(w.Body.String(), "claude") {
			t.Fatal("legacy discovery")
		}
	}
	for _, b := range []bool{true, false} {
		code, v, _ := runHandler(t, a, payload(MarkerClassifier, "Который сейчас час?", b))
		if code != 200 || !strings.Contains(v, "yandex") {
			t.Fatal("classifier")
		}
	}
}
