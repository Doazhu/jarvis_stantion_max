package tools

import (
	"bytes"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func FuzzReminderPhrase(f *testing.F) {
	for _, s := range []string{"напомни проверить звук через полчаса", "добавь напоминание о тесте в 18:20", "напомни проверить исход через двадцать пять минут", "список напоминаний", ""} {
		f.Add(s, int64(0))
	}
	f.Fuzz(func(t *testing.T, s string, skew int64) {
		if len(s) > 4096 || !utf8.ValidString(s) {
			return
		}
		now := time.Unix(1_750_000_000+skew%(365*24*3600), 0).UTC()
		got, ok := ParseNotesPhrase(s, now)
		if !ok {
			return
		}
		if got.Op != "add" && got.Op != "delete" && got.Op != "clear" && got.Op != "list" {
			t.Fatal("undefined notes operation")
		}
		if (got.Op == "add" || got.Op == "delete") && strings.TrimSpace(got.Body) == "" {
			t.Fatal("empty notes payload")
		}
		if got.DueAt != 0 && (got.DueAt <= now.Unix() || got.DueAt > now.Add(100*time.Hour).Unix()) {
			t.Fatal("reminder due outside input horizon")
		}
	})
}

func FuzzToolsConfig(f *testing.F) {
	for _, s := range []string{`{"version":1}`, contractSample, `{"version":1,"unknown":0}`, `{`, `[]`} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, raw []byte) {
		cfg, err := ParseConfig(raw)
		if err != nil {
			return
		}
		if !bytes.HasPrefix(bytes.TrimSpace(raw), []byte{'{'}) || cfg.Version != 1 || cfg.PIN.Mode != "panel" && cfg.PIN.Mode != "spoken" {
			t.Fatal("accepted non-object or invalid tools configuration")
		}
	})
}

func FuzzSpokenPIN(f *testing.F) {
	for _, s := range []string{"код два семь три", "подтверждаю 321", "триста сорок два", "0 1 4", "", "случайная фраза"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		if len(s) > 2048 {
			return
		}
		code, ok := ParseSpokenPIN(s)
		if ok && (len(code) != 3 || strings.ContainsFunc(code, func(r rune) bool { return r < '0' || r > '9' })) {
			t.Fatal("parser returned malformed code")
		}
		if ok {
			got, valid := ParseSpokenPIN(code)
			if !valid || got != code {
				t.Fatal("canonical code changed on reparse")
			}
		}
	})
}
