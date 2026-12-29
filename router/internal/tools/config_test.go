package tools

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const contractSample = `{
  "version": 1,
  "home_assistant": {"enabled": false, "url": "http://127.0.0.1:18090", "token_file": "/data/jarvis/ha.token", "timeout_ms": 1500, "max_entities": 24, "entities": [{"id": "light.example", "names": ["свет в комнате"], "actions": ["on", "off", "toggle", "brightness"]}]},
  "web": {"enabled": false, "timeout_ms": 6000, "max_bytes": 1048576},
  "notes": {"enabled": false, "path": "/data/jarvis/notes.db", "max_items": 500},
  "servers": {"enabled": false, "status_url": "", "restart": []},
  "sounds": {"enabled": false, "duck_pct": 30},
  "briefing": {"enabled": false},
  "mcp": {"enabled": false, "servers": []},
  "pin": {"mode": "panel", "ttl_s": 90, "attempts": 3, "lock_s": 900}
}`

func TestParseContractSampleAndValidation(t *testing.T) {
	cfg, err := ParseConfig([]byte(contractSample))
	if err != nil || cfg.Version != 1 || cfg.HomeAssistant.MaxEntities != 24 || cfg.PIN.Mode != "panel" {
		t.Fatalf("cfg=%+v err=%v", cfg, err)
	}

	badCases := []string{
		``,
		`   `,
		`null`,
		`  null  `,
		`[]`,
		`"hello"`,
		`123`,
		`true`,
		`{}`,
		`{"version": 1} {}`,
		`{"version": 1} null`,
		`{"version": 1} trailing`,
		`{"version": null}`,
		`{"version": 1, "home_assistant": null}`,
		`{"version": 1, "mcp": null}`,
		`{"version": 1, "notes": null}`,
		`{"version": 2}`,
		`{"version": 1, "unknown_field": true}`,
		`{"version": 1, "home_assistant": {"max_entities": 25}}`,
		`{"version": 1, "home_assistant": {"enabled": true, "url": "http://127.0.0.1:18090", "entities": [{"id": "light.a", "names": ["свет"], "actions": ["shell"]}]}}`,
		`{"version": 1, "servers": {"enabled": true, "restart": ["rm_rf"]}}`,
		`{"version": 1, "web": {"timeout_ms": 10}}`,
		`{"version": 1, "sounds": {"duck_pct": 95}}`,
		`{"version": 1, "pin": {"mode": "sms"}}`,
		`{"version": 1, "notes": {"enabled": true, "path": "relative.db"}}`,
	}
	for i, tc := range badCases {
		if _, err := ParseConfig([]byte(tc)); err == nil {
			t.Errorf("case %d unexpectedly passed: %s", i, tc)
		}
	}

	var many []HAEntity
	for i := 0; i < 25; i++ {
		many = append(many, HAEntity{ID: "light.l" + string(rune('a'+i)), Names: []string{"лампа"}, Actions: []string{"on"}})
	}
	if err := validateHA(HAConfig{TimeoutMS: 1500, MaxEntities: 24, Entities: many}); err == nil {
		t.Fatal("expected >24 entities rejected")
	}
}

func TestLoadConfigMissingPermAndErrorShape(t *testing.T) {
	dir := t.TempDir()
	missing := Load(filepath.Join(dir, "tools.json"))
	if missing.Active() {
		t.Fatal("missing must be inactive")
	}
	st := missing.Status(context.Background())
	if st.Configured || st.Error != "" {
		t.Fatalf("unexpected status for missing: %+v", st)
	}

	p := filepath.Join(dir, "tools.json")
	if err := os.WriteFile(p, []byte(contractSample), 0644); err != nil {
		t.Fatal(err)
	}
	badPerm := Load(p)
	if badPerm.Active() {
		t.Fatal("0644 must be inactive")
	}
	st = badPerm.Status(context.Background())
	if !st.Configured || st.Error == "" || len([]rune(st.Error)) > 160 || strings.ContainsAny(st.Error, `/"`) {
		t.Fatalf("bad error format: %+v", st)
	}

	if err := os.Chmod(p, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(`{"version":1,"extra":1}`), 0600); err != nil {
		t.Fatal(err)
	}
	badJSON := Load(p)
	if badJSON.Active() {
		t.Fatal("unknown field must disable tools")
	}
	st = badJSON.Status(context.Background())
	if !st.Configured || st.Error == "" || st.HomeAssistant.Enabled || st.Notes.Enabled {
		t.Fatalf("unexpected status: %+v", st)
	}

	exPath := filepath.Join("..", "..", "..", "configs", "tools.example.json")
	exRaw, err := os.ReadFile(exPath)
	if err != nil {
		t.Fatalf("read tools.example.json: %v", err)
	}
	exCfg, err := ParseConfig(exRaw)
	if err != nil {
		t.Fatalf("parse tools.example.json: %v", err)
	}
	if exCfg.HomeAssistant.Enabled || exCfg.Web.Enabled || exCfg.Notes.Enabled || exCfg.Servers.Enabled || exCfg.Sounds.Enabled || exCfg.Briefing.Enabled || exCfg.MCP.Enabled {
		t.Fatalf("tools.example.json must have all sections disabled by default: %+v", exCfg)
	}
}

func FuzzParseConfig(f *testing.F) {
	for _, seed := range []string{
		contractSample,
		`{"version":1}`,
		`null`,
		`[]`,
		`"text"`,
		`123`,
		``,
		`{}`,
		`{"version":1}{}`,
		`{"version":1,"home_assistant":null}`,
	} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, raw []byte) {
		cfg, err := ParseConfig(raw)
		if err != nil {
			return
		}
		trimmed := strings.TrimSpace(string(raw))
		if trimmed == "" || trimmed[0] != '{' || cfg.Version != 1 {
			t.Fatalf("accepted non-object or invalid version: raw=%q cfg=%+v", raw, cfg)
		}
	})
}
