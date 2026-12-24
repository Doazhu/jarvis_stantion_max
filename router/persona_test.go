package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"
)

func testStore(t *testing.T) *personaStore {
	t.Helper()
	dir := t.TempDir()
	data, err := os.ReadFile(filepath.Join("persona", stateName))
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, stateName), data, 0600); err != nil {
		t.Fatal(err)
	}
	return newPersonaStore(dir)
}

func TestPromptReload(t *testing.T) {
	s := testStore(t)
	for _, p := range []*promptFile{&s.core, &s.primary, &s.advanced} {
		path := filepath.Join(s.dir, p.name)
		s.snapshot()
		if p.text == "" {
			t.Fatal("missing factory prompt")
		}
		when := time.Unix(1600000000, 0)
		for _, text := range []string{"пример А", "пример Б", "", "   "} {
			if err := os.WriteFile(path, []byte(text), 0600); err != nil {
				t.Fatal(err)
			}
			when = when.Add(2 * time.Second)
			if err := os.Chtimes(path, when, when); err != nil {
				t.Fatal(err)
			}
			s.snapshot()
			if strings.TrimSpace(text) == "" {
				text = "пример Б"
			}
			if p.text != text {
				t.Fatal("reload/fallback", p.name)
			}
		}
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		s.snapshot()
		if p.text != "пример Б" {
			t.Fatal("missing fallback")
		}
	}
}

func TestHintsAndProfanity(t *testing.T) {
	s := testStore(t)
	first := s.snapshot()
	if first.state.Owner != "Хозяин" || len(first.state.Projects) != 2 || first.state.Profanity != "mirror" {
		t.Fatal("factory state")
	}
	st := first.state
	for _, mode := range []string{"off", "free", "contextual", "invalid"} {
		st.Profanity = mode
		data, _ := json.Marshal(st)
		if err := os.WriteFile(filepath.Join(s.dir, stateName), data, 0600); err != nil {
			t.Fatal(err)
		}
		turn := s.snapshot()
		if mode == "invalid" {
			mode = "off"
		}
		for _, stage := range []string{"primary", "think"} {
			prompt := turn.prompt(stage)
			if !strings.Contains(prompt, `"profanity":"`+mode+`"`) || (mode == "off" && !strings.Contains(prompt, "полностью запрещены")) {
				t.Fatal(stage, mode)
			}
			if strings.Contains(prompt, `"turn_hint":`) != (stage == "primary") {
				t.Fatal("hint scope", stage)
			}
		}
	}
	prev := -1
	for i := 0; i < 500; i++ {
		turn := s.snapshot()
		if turn.hint < 0 || turn.hint >= 6 || prev == turn.hint {
			t.Fatal("hint repeat or out of range")
		}
		prev = turn.hint
	}
	t.Log("hints=500 adjacent_repeats=0")
}

func TestAtomicState(t *testing.T) {
	s := testStore(t)
	path := filepath.Join(s.dir, stateName)
	old, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer old.Close()
	addresses := []string{"Сэр", "Хозяин", "Босс", "Шеф", "Без обращения"}
	for i := 0; i < 15; i++ {
		if err := s.record(fmt.Sprintf("%s, %d %s. Реплика %d!", addresses[i%5], i, strings.Repeat("ж", 100), i), true); err != nil {
			t.Fatal(err)
		}
		st := s.snapshot().state
		want := strings.ToLower(addresses[i%5])
		if i%5 == 4 {
			want = ""
		}
		if st.Address != want {
			t.Fatal("address", i)
		}
	}
	after, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	before, _ := old.Stat()
	if os.SameFile(before, after) || after.Mode().Perm() != 0600 {
		t.Fatal("expected atomic replacement and 0600")
	}
	state := newPersonaStore(s.dir).snapshot().state
	if len(state.Openings) != 8 || len(state.Jokes) != 5 || state.Jokes[0] != "Реплика 10" {
		t.Fatal("limits or persistence")
	}
	for _, v := range state.Openings {
		if utf8.RuneCountInString(v) > 60 || !utf8.ValidString(v) {
			t.Fatal("clip")
		}
	}
	items, _ := os.ReadDir(s.dir)
	if len(items) != 1 {
		t.Fatal("extra persisted files")
	}
	t.Logf("mode=%04o openings=%d jokes=%d atomic=true", after.Mode().Perm(), len(state.Openings), len(state.Jokes))
	broken := []byte("{")
	if err := os.WriteFile(path, broken, 0600); err != nil {
		t.Fatal(err)
	}
	if err := s.record("Пример", false); err == nil {
		t.Fatal("overwriting unreadable state")
	}
	data, _ := os.ReadFile(path)
	if string(data) != "{" || len(s.snapshot().state.Openings) != 8 {
		t.Fatal("broken state")
	}
}

func TestConcurrentTurns(t *testing.T) {
	s := testStore(t)
	var wg sync.WaitGroup
	for i := range 24 {
		wg.Go(func() {
			turn := s.snapshot()
			if err := s.record(fmt.Sprintf("Ответ %d, без подробностей.", i), true); err != nil {
				t.Error(err)
			}
			_ = turn.prompt("primary")
			b, err := os.ReadFile(filepath.Join(s.dir, stateName))
			if err != nil || !json.Valid(b) {
				t.Error("non-atomic state")
			}
		})
	}
	wg.Wait()
	if a, b := s.counts(); a != 8 || b != 5 {
		t.Fatal(a, b)
	}
}
