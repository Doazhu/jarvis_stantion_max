package main

import (
	"context"
	"os"
	"strings"
	"testing"

	"jarvis-router/internal/providers"
)

func TestContainsProfanity(t *testing.T) {
	positives := []string{"бля", "блядь", "БЛЯТЬ!", "блядский", "ебать", "ёбаный", "ёбнутый", "ЕБАНУЛСЯ", "заебало", "заЕБАЛИ", "отъебись", "съёбывает", "разъебали", "долбоёб", "ебаного", "хуй", "хуйня", "хуйни", "хуйнёй", "хуём", "нахуй", "охуеть", "похуй", "нихуя", "хуёвый", "пизда", "пиздец", "пиздой", "пиздят", "распиздяй", "ёпта", "мудак", "сука"}
	negatives := []string{"тебя", "себе", "небо", "хлеб", "ребята", "колебания", "употреблять", "оскорблять", "застрахуй", "стебель", "страхуй", "подстрахуй", "небеса", "хлебный", "хлеба", "мебель", "рубля", "себестоимость", "ебитда", "бляха", "корабля", "потреблять", "оскорблений", "***", "**", "звёзды ****", "бл***", "х***", "*** × 5", "слово вхуйне", "свет", "почему сервер тормозит", "разберёмся", "крепкое словцо", "язва", "хуже", "ебэй"}
	for _, word := range positives {
		if !containsProfanity("Ну, «"+strings.ToUpper(word)+"»...") || !containsProfanity(strings.ToLower(word)) {
			t.Errorf("positive %q", word)
		}
	}
	for _, word := range negatives {
		if containsProfanity("А " + strings.ToUpper(word) + "?") {
			t.Errorf("negative %q", word)
		}
	}
	t.Logf("raw_variants=%d clean=%d", len(positives)*2, len(negatives))
}
func TestMirrorOffStickyAndHints(t *testing.T) {
	s := testStore(t)
	for i, q := range []string{"блядь", "первый", "второй", "третий", "четвёртый"} {
		turn := s.forTurn(q, 2)
		if turn.matched != (i == 0) || turn.mirror != (i < 3) {
			t.Fatal(i)
		}
		for _, stage := range []string{"primary", "think"} {
			p := turn.prompt(stage)
			if strings.Contains(p, mirrorInstruction) != (i < 3) || turn.mirror && strings.Contains(p, `"turn_hint":`) {
				t.Fatal(i, stage)
			}
		}
	}
	s.forTurn("блядь", 3)
	if err := s.update(func(st *voiceState) { st.Profanity = "off" }); err != nil {
		t.Fatal(err)
	}
	if v := s.forTurn("блядь", 3); v.mirror || v.matched || strings.Contains(v.prompt("primary"), mirrorInstruction) {
		t.Fatal("off")
	}
	if err := s.update(func(st *voiceState) { st.Profanity = "mirror" }); err != nil {
		t.Fatal(err)
	}
	if s.forTurn("привет", 3).mirror {
		t.Fatal("sticky survived off")
	}
}
func TestModerationAndCostBoundary(t *testing.T) {
	for _, tc := range []struct {
		kind               string
		direct, allow, off bool
		q                  string
		first              scripted
		calls              int
		provider           string
		valid              bool
	}{
		{"moderated", false, true, false, "блядь", scripted{moderated: true, issue: "moderation"}, 2, providers.Think, true},
		{"refusal", false, true, false, "блядь", scripted{answer: "Давайте сменим тему."}, 2, providers.Think, true},
		{"tone", false, true, false, "блядь", scripted{answer: "Давайте общаться без мата."}, 2, providers.Think, true},
		{"allowed_clean_answer", false, true, false, "блядь", scripted{answer: "Проверь нагрузку."}, 1, providers.Primary, true},
		{"disabled", false, false, false, "блядь", scripted{moderated: true, issue: "moderation"}, 1, providers.Primary, false},
		{"off", true, true, true, "блядь", scripted{moderated: true, issue: "moderation"}, 1, providers.Primary, false},
		{"regular", false, true, false, "пример", scripted{moderated: true, issue: "moderation"}, 1, providers.Primary, false},
		{"direct", true, true, false, "блядь", scripted{answer: "Ответ."}, 1, providers.Think, true},
		{"think", false, true, false, "подумай, блядь", scripted{moderated: true, issue: "moderation"}, 1, providers.Think, false},
		{"star", true, true, false, "сервер ***", scripted{moderated: true, issue: "moderation"}, 1, providers.Primary, false},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			a, seen := makeApp(t, tc.first, scripted{answer: "**Блядь**, таймаут. *хмыкает*"})
			a.cfg.ProfanityFallbackToThink = tc.allow
			a.cfg.RouteProfanityToThink = tc.direct
			if tc.off {
				if err := a.persona.update(func(st *voiceState) { st.Profanity = "off" }); err != nil {
					t.Fatal(err)
				}
			}
			v := a.answer(context.Background(), tc.q, false)
			if len(*seen) != tc.calls || v.calls != tc.calls || v.fallback != (tc.calls == 2) || v.provider != tc.provider || v.valid != tc.valid {
				t.Fatal("route mismatch")
			}
			for _, r := range *seen {
				if strings.Contains(r.System, mirrorInstruction) != (!tc.off && containsProfanity(tc.q)) {
					t.Fatal("directive")
				}
			}
			if v.fallback && ((*seen)[0].Provider != providers.Primary || (*seen)[1].Provider != providers.Think || v.reply.Text != "Блядь, таймаут.") {
				t.Fatal("retry changed text")
			}
			if !v.valid && v.reply.Text != refused {
				t.Fatal("must not speak provider refusal")
			}
		})
	}
}
func TestNoDialogInMetadata(t *testing.T) {
	a, _ := makeApp(t, scripted{answer: "**Блядь**, сеть опять тормозит. *вздыхает* 🙂"})
	_, b, l := runHandler(t, a, payload("", "Сервер, блядь, завис?", true))
	data, _ := os.ReadFile(a.metrics.path())
	if !strings.Contains(b, "Блядь, сеть опять тормозит.") || !strings.Contains(l, "profanity_matched=true") || !strings.Contains(l, "answer_profanity=true") || !strings.Contains(l, "profanity_fallback=false") || !strings.Contains(l, "markdown=false") {
		t.Fatal("sanitizer/metadata")
	}
	if strings.Contains(strings.ToLower(l+string(data)), "блядь") || strings.Contains(l, "Сервер") || strings.Contains(l, "тормозит") {
		t.Fatal("raw transcript in metadata")
	}
}
