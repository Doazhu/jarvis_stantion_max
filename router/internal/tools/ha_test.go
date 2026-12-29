package tools

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestHomeAssistantFastPathAndAmbiguity(t *testing.T) {
	tokFile := filepath.Join(t.TempDir(), "ha.token")
	if err := os.WriteFile(tokFile, []byte("ha-secret-token\n"), 0600); err != nil {
		t.Fatal(err)
	}
	type haCall struct {
		Path string
		Body map[string]any
		Auth string
	}
	var mu sync.Mutex
	var calls []haCall
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		calls = append(calls, haCall{Path: r.URL.Path, Body: body, Auth: r.Header.Get("Authorization")})
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`[]`))
	}))
	defer srv.Close()

	ha := NewHomeAssistant(HAConfig{
		Enabled:     true,
		URL:         srv.URL,
		TokenFile:   tokFile,
		TimeoutMS:   1500,
		MaxEntities: 24,
		Entities: []HAEntity{
			{ID: "light.room", Names: []string{"свет в комнате"}, Actions: []string{"on", "off", "toggle", "brightness"}},
			{ID: "light.kitchen", Names: []string{"лампа на кухне", "свет на кухне"}, Actions: []string{"on", "off", "brightness"}},
			{ID: "switch.fan", Names: []string{"вентилятор"}, Actions: []string{"on", "off", "toggle"}},
		},
	}, srv.Client().Transport)

	ctx := context.Background()
	cases := []struct {
		phrase   string
		wantPath string
		wantID   string
		wantKey  string
		wantVal  float64
	}{
		{"включи свет в комнате", "/api/services/light/turn_on", "light.room", "", 0},
		{"в комнате свет выключи", "/api/services/light/turn_off", "light.room", "", 0},
		{"погаси лампу на кухне", "/api/services/light/turn_off", "light.kitchen", "", 0},
		{"на кухне лампу сделай ярче", "/api/services/light/turn_on", "light.kitchen", "brightness_step_pct", 20},
		{"свет в комнате на 30 процентов", "/api/services/light/turn_on", "light.room", "brightness_pct", 30},
		{"переключи вентилятор", "/api/services/switch/toggle", "switch.fan", "", 0},
	}

	for _, tc := range cases {
		mu.Lock()
		before := len(calls)
		mu.Unlock()
		reply, handled, err := ha.Handle(ctx, tc.phrase)
		if err != nil || !handled || reply == "" {
			t.Fatalf("phrase=%q reply=%q handled=%t err=%v", tc.phrase, reply, handled, err)
		}
		mu.Lock()
		if len(calls) != before+1 {
			mu.Unlock()
			t.Fatalf("phrase=%q expected 1 call, got %d", tc.phrase, len(calls)-before)
		}
		c := calls[len(calls)-1]
		mu.Unlock()
		if c.Path != tc.wantPath || c.Body["entity_id"] != tc.wantID || c.Auth != "Bearer ha-secret-token" {
			t.Fatalf("phrase=%q call=%+v", tc.phrase, c)
		}
		if tc.wantKey != "" && c.Body[tc.wantKey] != tc.wantVal {
			t.Fatalf("phrase=%q body=%+v", tc.phrase, c.Body)
		}
	}

	mu.Lock()
	beforeAmb := len(calls)
	mu.Unlock()
	reply, handled, err := ha.Handle(ctx, "включи свет")
	if err != nil || !handled || !strings.Contains(reply, "Уточните") {
		t.Fatalf("expected clarification, got reply=%q handled=%t err=%v", reply, handled, err)
	}
	mu.Lock()
	if len(calls) != beforeAmb {
		mu.Unlock()
		t.Fatal("ambiguous phrase must not call HA")
	}
	mu.Unlock()

	reply, handled, err = ha.Handle(ctx, "сделай вентилятор на 30 процентов")
	if err != nil || !handled || !strings.Contains(reply, "не поддерживается") {
		t.Fatalf("disallowed action: reply=%q handled=%t err=%v", reply, handled, err)
	}

	if _, handled, _ = ha.Handle(ctx, "включи логику и объясни теорему"); handled {
		t.Fatal("non-HA phrase must not be handled")
	}

	st := ha.Status()
	if !st.Enabled || !st.OK || st.Entities != 3 || st.Limit != 24 || st.LatencyMS == nil {
		t.Fatalf("status=%+v", st)
	}
}

func TestHADomainAndProbe(t *testing.T) {
	var mu sync.Mutex
	var paths []string
	var apiProbed int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		if r.Method == http.MethodGet && r.URL.Path == "/api/" {
			apiProbed++
		} else {
			paths = append(paths, r.URL.Path)
		}
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"message":"API running."}`))
	}))
	defer srv.Close()

	ha := NewHomeAssistant(HAConfig{
		Enabled:     true,
		URL:         srv.URL,
		TimeoutMS:   1500,
		MaxEntities: 24,
		Entities: []HAEntity{
			{ID: "cover.curtains", Names: []string{"шторы в гостиной"}, Actions: []string{"on", "off"}},
			{ID: "vacuum.robot", Names: []string{"пылесос"}, Actions: []string{"on", "off"}},
			{ID: "scene.movie", Names: []string{"кино"}, Actions: []string{"on"}},
			{ID: "light.dimmer", Names: []string{"подсветка"}, Actions: []string{"on", "brightness"}},
			{ID: "light.full", Names: []string{"люстра"}, Actions: []string{"on", "off", "brightness"}},
		},
	}, srv.Client().Transport)

	beforeSt := ha.Status()
	if beforeSt.OK || beforeSt.LatencyMS != nil {
		t.Fatalf("before probe expected ok=false latency_ms=nil, got %+v", beforeSt)
	}
	ha.TriggerHealthCheck(context.Background())
	for limit := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		if st := ha.Status(); st.OK && st.LatencyMS != nil {
			break
		}
		if time.Now().After(limit) {
			t.Fatal("health check did not finish")
		}
	}

	ctx := context.Background()
	table := []struct {
		phrase   string
		wantPath string
		wantCall bool
	}{
		{"открой шторы в гостиной", "/api/services/cover/open_cover", true},
		{"закрой шторы в гостиной", "/api/services/cover/close_cover", true},
		{"включи пылесос", "/api/services/vacuum/start", true},
		{"выключи пылесос", "/api/services/vacuum/return_to_base", true},
		{"включи кино", "/api/services/scene/turn_on", true},
		{"поставь подсветку на 0 процентов", "", false},
		{"поставь люстру на 0 процентов", "/api/services/light/turn_off", true},
	}
	for _, tc := range table {
		mu.Lock()
		n0 := len(paths)
		mu.Unlock()
		reply, handled, err := ha.Handle(ctx, tc.phrase)
		if err != nil || !handled || reply == "" {
			t.Fatalf("phrase=%q reply=%q handled=%t err=%v", tc.phrase, reply, handled, err)
		}
		mu.Lock()
		n1 := len(paths)
		last := ""
		if n1 > n0 {
			last = paths[n1-1]
		}
		mu.Unlock()
		if tc.wantCall && (n1 != n0+1 || last != tc.wantPath) {
			t.Fatalf("phrase=%q want %q got %q (calls=%d)", tc.phrase, tc.wantPath, last, n1-n0)
		}
		if !tc.wantCall && n1 != n0 {
			t.Fatalf("phrase=%q must not call HA, got %q", tc.phrase, last)
		}
	}

	invalidDomainActs := []HAEntity{
		{ID: "cover.c1", Names: []string{"шторы"}, Actions: []string{"brightness"}},
		{ID: "switch.s1", Names: []string{"розетка"}, Actions: []string{"brightness"}},
		{ID: "scene.sc1", Names: []string{"вечер"}, Actions: []string{"off"}},
		{ID: "vacuum.v1", Names: []string{"пылесос"}, Actions: []string{"toggle"}},
	}
	for _, e := range invalidDomainActs {
		if err := validateHA(HAConfig{TimeoutMS: 1500, MaxEntities: 24, Entities: []HAEntity{e}}); err == nil {
			t.Errorf("expected invalid domain+action rejected: %+v", e)
		}
	}
}
