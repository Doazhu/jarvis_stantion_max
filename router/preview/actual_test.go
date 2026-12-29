package preview

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	"jarvis-router/internal/routing"
)

// Use the previous ten station matchers as inputs to the production migration,
// then feed the output to the matching functions from this bridge build.
func ruleSet(t *testing.T, def string) RoutingPolicy {
	t.Helper()
	old := originalPolicy()
	type obj = map[string]any
	var rows []obj
	for _, r := range old.rules {
		patt := ""
		if r.regex != nil {
			patt = strings.TrimPrefix(r.regex.String(), "(?i)")
		}
		row := obj{"name": r.name, "route": r.route, "match": obj{"regex": patt, "contains_any": r.any, "contains_none": r.none, "contains_all_groups": r.groups, "starts_with_any": r.prefix}}
		if strings.HasPrefix(r.name, "jarvis_") {
			row["system_prompt"] = "JARVIS_LOCAL_EXEC"
		}
		rows = append(rows, row)
	}
	oldData, _ := json.Marshal(obj{"mode": "hybrid", "conversation_log": obj{"enabled": true}, "routing": obj{"rules": rows, "default_route": "yandex", "classifier": obj{"enabled": true}, "refusal": obj{"enabled": true}}})
	b, err := routing.Prepare(oldData, strings.TrimPrefix(old.rules[0].regex.String(), "(?i)"), def)
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		Logs    struct{ Enabled bool } `json:"conversation_log"`
		Routing struct {
			Rules []struct {
				Name, Route string
				System      string `json:"system_prompt"`
				Disabled    bool
				Match       struct {
					Any    []string   `json:"contains_any"`
					None   []string   `json:"contains_none"`
					Groups [][]string `json:"contains_all_groups"`
					Prefix []string   `json:"starts_with_any"`
					Regex  string
				}
			}
			Default             string `json:"default_route"`
			Classifier, Refusal struct{ Enabled bool }
		}
	}
	if json.Unmarshal(b, &cfg) != nil || cfg.Logs.Enabled || cfg.Routing.Default != def || cfg.Routing.Classifier.Enabled || cfg.Routing.Refusal.Enabled {
		t.Fatal("config switches")
	}
	p := RoutingPolicy{defaultRoute: cfg.Routing.Default}
	for _, r := range cfg.Routing.Rules {
		if r.Disabled {
			continue
		}
		cr := compiledRule{name: r.Name, route: r.Route, systemPrompt: r.System, any: r.Match.Any, none: r.Match.None, prefix: r.Match.Prefix, groups: r.Match.Groups}
		if r.Match.Regex != "" {
			cr.regex = regexp.MustCompile("(?i)" + r.Match.Regex)
		}
		p.rules = append(p.rules, cr)
	}
	if p.rules[0].name != "jarvis_spotify_tv_aliases" || p.rules[1].name != "jarvis_think" || p.rules[2].name != "yandex_services" {
		t.Fatal("order")
	}
	return p
}
func TestDecisionIncludingPromptPriority(t *testing.T) {
	for _, def := range []string{"llm", "yandex"} {
		p := ruleSet(t, def)
		for expect, words := range map[string][]string{
			"jarvis_spotify_tv_aliases": {"включи ди-джея", "дневной плейлист", "дневной плейлист", "любимые треки", "включи избранные песни", "стоп", "назад", "дальше"},
			"jarvis_think":              {"подумай", "поразмышляй, поставь таймер", "подумай, который сейчас час", "спроси ИИ, какая сегодня погода", "Джарвис подумай почему в Go может утечь горутина", "подумай, дневной плейлист"},
			"yandex_services":           {"который сейчас час?", "какая сегодня дата", "какая сегодня дата", "дата", "сколько сейчас времени", "громче", "тише", "сделай потише", "не включай музыку", "напомни завтра про проект", "список напоминаний", "прогноз погоды", "разбуди меня по будильнику", "поставь таймер", "погода завтра"},
			"jarvis_default":            {"как тебе идея перепрошивать колонку ночью?", "кто такой диджей", "кто говорит громче", "расскажи о музыке", "почему сервер тормозит", "ты подумай о проекте", "подумайте", "почему в Go может утечь горутина?"},
		} {
			for _, w := range words {
				for _, q := range []string{w, strings.ToUpper(w)} {
					hit, ok := p.matchPromptRule(q)
					if !ok {
						hit = p.Preview(q)
					}
					if hit.Rule != expect || expect == "jarvis_default" && hit.Route != def || expect == "jarvis_spotify_tv_aliases" && hit.SystemPrompt != "JARVIS_LOCAL_EXEC" {
						t.Errorf("%q => %s/%s want %s", q, hit.Rule, hit.Route, expect)
					}
				}
			}
		}
	}
}
