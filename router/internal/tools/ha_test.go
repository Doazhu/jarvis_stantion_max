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
	if !st.Enabled || !st.OK || st.Entities != 3 || st.Limit != 24 {
		t.Fatalf("status=%+v", st)
	}
}
