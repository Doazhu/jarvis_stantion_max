package main

import (
	"strings"
	"testing"
)

func TestCorpusValidation(t *testing.T) {
	const valid = `{"id":"a","group":"новая группа","text":"Проверка ёлки!","expect":{"rule":"jarvis_default","route":"llm"},"source":"legacy/test"}`
	caseB := strings.ReplaceAll(strings.ReplaceAll(valid, `"id":"a"`, `"id":"b"`), "Проверка ёлки!", "проверка Елки.")
	for _, tc := range []struct {
		name, lines string
		gold, pass  bool
	}{
		{"snapshot", valid, false, true},
		{"duplicate", valid + "\n" + caseB, false, false},
		{"unknown-field", strings.Replace(valid, `"id":"a"`, `"extra":1,"id":"a"`, 1), false, false},
		{"duplicate-key", strings.Replace(valid, `"id":"a"`, `"id":"a","id":"b"`, 1), false, false},
		{"live-config-in-snapshot", strings.Replace(valid, "legacy/test", "legacy/"+"10."+"0.0.2", 1), false, false},
		{"documentation-net", strings.Replace(valid, "legacy/test", "legacy/192.0.2.1", 1), false, true},
		{"gold", strings.Replace(valid, "jarvis_default", "assistant", 1), true, true},
		{"gold-compound", strings.Replace(valid, `"rule":"jarvis_default","route":"llm"`, `"rule":"compound","route":null`, 1), true, true},
		{"gold-wrong-route", strings.Replace(valid, "jarvis_default", "repeat", 1), true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := scanCorpus(strings.NewReader(tc.lines), "test", map[string]bool{}, map[string]sample{}, tc.gold, func(sample) {})
			if (err == nil) != tc.pass {
				t.Fatalf("pass=%t error=%v", tc.pass, err)
			}
		})
	}
}

func TestRevisionGate(t *testing.T) {
	t.Setenv(liveConfigEnv, "")
	p, n, live, err := loadPolicy()
	if err != nil || n != 12 || live || p.Revision() != publicRevision {
		t.Fatal("public revision gate failed")
	}
	t.Setenv(liveConfigEnv, publicConfig)
	if _, _, live, err := loadPolicy(); !live || err == nil {
		t.Fatal("public config was accepted as live")
	}
}
