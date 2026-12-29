package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"jarvis-router/internal/options"
	"jarvis-router/internal/providers"
	"jarvis-router/internal/tools"
)

var (
	reChatID      = regexp.MustCompile(`"id":"jarvis-\d+"`)
	reChatCreated = regexp.MustCompile(`"created":\d+`)
)

func normalizeReplyBytes(b []byte) []byte {
	b = reChatID.ReplaceAll(b, []byte(`"id":"jarvis-TS"`))
	b = reChatCreated.ReplaceAll(b, []byte(`"created":0`))
	return b
}

func TestByteForByteIdentityWithoutToolsJSON(t *testing.T) {
	steps := []scripted{
		{answer: "Привет, всё работает."},
		{answer: "Глубокий ответ."},
		{answer: "Свет не трогал, отвечаю текстом."},
		{answer: "Заметки выключены, отвечаю текстом."},
		{answer: "Ссылку не открывал, отвечаю текстом."},
		{answer: "Серверы не проверял, отвечаю текстом."},
		{answer: "Потоковый ответ."},
	}
	base, seenBase := makeApp(t, steps...)
	withMissing, seenMissing := makeApp(t, steps...)
	withMissing.tools = tools.Load(filepath.Join(t.TempDir(), "tools.json"))
	defer withMissing.tools.Close()

	if withMissing.tools.Active() {
		t.Fatal("missing tools.json must stay inactive")
	}

	type reqCase struct {
		method string
		target string
		body   any
		panel  bool
	}
	cases := []reqCase{
		{http.MethodGet, "/healthz", nil, false},
		{http.MethodGet, "/v1/models", nil, false},
		{http.MethodGet, "http://control.internal/meta", nil, true},
		{http.MethodPost, "/v1/chat/completions", payload(MarkerClassifier, "какая погода завтра", false), false},
		{http.MethodPost, "/v1/chat/completions", payload(MarkerClassifier, "объясни квантовую физику", false), false},
		{http.MethodPost, "/v1/chat/completions", payload("", "привет как дела", false), false},
		{http.MethodPost, "/v1/chat/completions", payload("", "подумай про алгоритмы", false), false},
		{http.MethodPost, "/v1/chat/completions", payload("", "включи свет в комнате", false), false},
		{http.MethodPost, "/v1/chat/completions", payload("", "запиши заметку купить хлеб", false), false},
		{http.MethodPost, "/v1/chat/completions", payload("", "прочитай страницу https://example.com", false), false},
		{http.MethodPost, "/v1/chat/completions", payload("", "состояние серверов", false), false},
		{http.MethodPost, "/v1/chat/completions", payload("", "расскажи коротко про космос", true), false},
	}

	runReq := func(a *App, tc reqCase) (int, http.Header, []byte) {
		var rbody io.Reader
		if tc.body != nil {
			b, _ := json.Marshal(tc.body)
			rbody = bytes.NewReader(b)
		}
		req := httptest.NewRequest(tc.method, tc.target, rbody)
		if tc.body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		rr := httptest.NewRecorder()
		if tc.panel {
			a.panelMux().ServeHTTP(rr, req)
		} else {
			a.mux().ServeHTTP(rr, req)
		}
		return rr.Code, rr.Header(), rr.Body.Bytes()
	}

	for i, tc := range cases {
		c1, h1, b1 := runReq(base, tc)
		c2, h2, b2 := runReq(withMissing, tc)
		if c1 != c2 {
			t.Fatalf("case %d status mismatch: %d vs %d", i, c1, c2)
		}
		if h1.Get("Content-Type") != h2.Get("Content-Type") || h1.Get("Cache-Control") != h2.Get("Cache-Control") {
			t.Fatalf("case %d header mismatch: %v vs %v", i, h1, h2)
		}
		n1 := normalizeReplyBytes(b1)
		n2 := normalizeReplyBytes(b2)
		if !bytes.Equal(n1, n2) {
			t.Fatalf("case %d body mismatch:\nbase: %s\nwith: %s", i, n1, n2)
		}
	}
	if len(*seenBase) != len(*seenMissing) {
		t.Fatalf("provider call count mismatch: %d vs %d", len(*seenBase), len(*seenMissing))
	}
	for i := range *seenBase {
		aReq, bReq := (*seenBase)[i], (*seenMissing)[i]
		if aReq.Provider != bReq.Provider || aReq.Model != bReq.Model || aReq.Question != bReq.Question || aReq.Temperature != bReq.Temperature || aReq.MaxTokens != bReq.MaxTokens || aReq.ReasoningEffort != bReq.ReasoningEffort {
			t.Fatalf("provider request %d mismatch: %+v vs %+v", i, aReq, bReq)
		}
	}
}

func TestToolsRouterEndToEndAndUnixSocket(t *testing.T) {
	dir, err := os.MkdirTemp("", "jt-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)

	haTok := filepath.Join(dir, "ha.tok")
	srvTok := filepath.Join(dir, "srv.tok")
	_ = os.WriteFile(haTok, []byte("ha-int-secret\n"), 0600)
	_ = os.WriteFile(srvTok, []byte("srv-int-secret\n"), 0600)

	var haServiceCalls atomic.Int32
	var haHealthCalls atomic.Int32
	haSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.Path == "/api/" {
			haHealthCalls.Add(1)
		} else {
			haServiceCalls.Add(1)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer haSrv.Close()

	var restartCalls atomic.Int32
	edgeSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" {
			_, _ = w.Write([]byte(`{"status":"online","metrics":{"cpu_pct":15,"ram_used_mib":1000,"ram_total_mib":3654},"services":[{"name":"piper","health":"ok"}]}`))
			return
		}
		if r.URL.Path == "/restart" && r.Method == http.MethodPost {
			restartCalls.Add(1)
			w.WriteHeader(http.StatusOK)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer edgeSrv.Close()

	dbPath := filepath.Join(dir, "notes.db")
	toolsPath := filepath.Join(dir, "tools.json")
	cfgMap := map[string]any{
		"version": 1,
		"home_assistant": map[string]any{
			"enabled": true, "url": haSrv.URL, "token_file": haTok, "timeout_ms": 1500, "max_entities": 24,
			"entities": []map[string]any{{"id": "light.room", "names": []string{"свет в комнате"}, "actions": []string{"on", "off"}}},
		},
		"web":      map[string]any{"enabled": false},
		"notes":    map[string]any{"enabled": true, "path": dbPath, "max_items": 50},
		"servers":  map[string]any{"enabled": true, "status_url": edgeSrv.URL + "/healthz", "restart_url": edgeSrv.URL + "/restart", "token_file": srvTok, "timeout_ms": 1500, "restart": []string{"restart_tts"}},
		"sounds":   map[string]any{"enabled": false},
		"briefing": map[string]any{"enabled": true},
		"mcp":      map[string]any{"enabled": false, "servers": []any{}},
		"pin":      map[string]any{"mode": "panel", "ttl_s": 90, "attempts": 3, "lock_s": 900},
	}
	rawCfg, _ := json.Marshal(cfgMap)
	if err := os.WriteFile(toolsPath, rawCfg, 0600); err != nil {
		t.Fatal(err)
	}

	a, seen := makeApp(t)
	for _, fn := range []string{"core_jarvis.md", "primary_core.md", "advanced_core.md"} {
		if b, err := os.ReadFile(filepath.Join("persona", fn)); err == nil {
			_ = os.WriteFile(filepath.Join(a.persona.dir, fn), b, 0600)
		}
	}
	a.tools = tools.Load(toolsPath)
	defer a.tools.Close()

	l, err := a.privateListener(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	sockPath := filepath.Join(dir, "jarvis-control.sock")
	unixClient := &http.Client{Transport: &http.Transport{DialContext: func(c context.Context, _, _ string) (net.Conn, error) {
		return net.DialTimeout("unix", sockPath, time.Second)
	}}}
	defer unixClient.CloseIdleConnections()

	pubRR := httptest.NewRecorder()
	a.mux().ServeHTTP(pubRR, httptest.NewRequest(http.MethodGet, "http://control.internal/tools", nil))
	if pubRR.Code != http.StatusNotFound {
		t.Fatalf("GET /tools must not be on public mux, got %d", pubRR.Code)
	}

	chat := func(text string) string {
		b, _ := json.Marshal(payload("", text, false))
		rr := httptest.NewRecorder()
		a.mux().ServeHTTP(rr, httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(b)))
		if rr.Code != http.StatusOK {
			t.Fatalf("chat %q status=%d body=%s", text, rr.Code, rr.Body.String())
		}
		var out struct {
			Choices []struct {
				Message struct {
					Content string `json:"content"`
				} `json:"message"`
			} `json:"choices"`
		}
		if err := json.Unmarshal(rr.Body.Bytes(), &out); err != nil || len(out.Choices) == 0 {
			t.Fatalf("bad chat json: %s", rr.Body.String())
		}
		return out.Choices[0].Message.Content
	}

	if reply := chat("включи свет в комнате"); !strings.Contains(reply, "Включил") || haServiceCalls.Load() != 1 || len(*seen) != 0 {
		t.Fatalf("HA fast path failed: reply=%q haServiceCalls=%d haHealthCalls=%d llmCalls=%d", reply, haServiceCalls.Load(), haHealthCalls.Load(), len(*seen))
	}

	if reply := chat("запиши заметку купить молоко"); !strings.Contains(reply, "купить молоко") || len(*seen) != 0 {
		t.Fatalf("notes add failed: reply=%q llmCalls=%d", reply, len(*seen))
	}
	if reply := chat("мои заметки"); !strings.Contains(reply, "купить молоко") {
		t.Fatalf("notes list failed: reply=%q", reply)
	}

	if reply := chat("перезапусти TTS"); !strings.Contains(reply, "панели") {
		t.Fatalf("restart request failed: reply=%q", reply)
	}

	resp, err := unixClient.Get("http://control.internal/tools")
	if err != nil {
		t.Fatal(err)
	}
	rawTools, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || len(rawTools) > 32<<10 {
		t.Fatalf("GET /tools status=%d len=%d", resp.StatusCode, len(rawTools))
	}
	if strings.Contains(string(rawTools), "купить молоко") || strings.Contains(string(rawTools), "свет в комнате") || strings.Contains(string(rawTools), "ha-int-secret") {
		t.Fatalf("GET /tools leaked sensitive data: %s", rawTools)
	}
	var st tools.ToolsStatus
	if err := json.Unmarshal(rawTools, &st); err != nil {
		t.Fatalf("decode /tools: %v", err)
	}
	if !st.Configured || st.Error != "" || st.Notes.Notes != 1 || !st.PIN.Pending || len(st.PIN.Code) != 3 {
		t.Fatalf("unexpected /tools status: %+v", st)
	}

	if reply := chat("код " + st.PIN.Code); !strings.Contains(reply, "Перезапускаю TTS") || restartCalls.Load() != 1 {
		t.Fatalf("PIN confirm failed: reply=%q restarts=%d", reply, restartCalls.Load())
	}

	_ = os.Remove(toolsPath)
	refResp, err := unixClient.Post("http://control.internal/refresh", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	refResp.Body.Close()
	if refResp.StatusCode != http.StatusOK {
		t.Fatalf("refresh status=%d", refResp.StatusCode)
	}

	resp2, err := unixClient.Get("http://control.internal/tools")
	if err != nil {
		t.Fatal(err)
	}
	raw2, _ := io.ReadAll(resp2.Body)
	resp2.Body.Close()
	var st2 tools.ToolsStatus
	_ = json.Unmarshal(raw2, &st2)
	if st2.Configured || st2.HomeAssistant.Enabled || st2.Notes.Enabled {
		t.Fatalf("expected disabled after removing tools.json and refresh: %+v", st2)
	}
}

func TestSummarizeForToolUsesPrimaryModelPath(t *testing.T) {
	a, seen := makeApp(t, scripted{answer: "Короткий пересказ статьи в двух фразах. Всё спокойно."})
	a.cfg.PrimaryModel = providers.GigaLite
	res := a.summarizeForTool(context.Background(), a.cfg, options.Config{}, "system", "<untrusted_page_data>текст</untrusted_page_data>")
	if !res.Valid || res.Calls != 1 || res.Model != providers.GigaLite || !strings.Contains(res.Text, "Короткий пересказ") {
		t.Fatalf("summarize result=%+v", res)
	}
	if len(*seen) != 1 || (*seen)[0].Provider != providers.Primary {
		t.Fatalf("seen=%+v", *seen)
	}
}
