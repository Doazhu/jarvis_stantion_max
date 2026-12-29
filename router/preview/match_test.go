package preview

import (
	"os"
	"strings"
	"testing"
)

func TestStaticRules(t *testing.T) {
	p := ruleSet(t, "llm")
	if len(p.rules) != 12 {
		t.Fatal(len(p.rules))
	}
	for idx, file := range map[int]string{0: "spotify"} {
		pattern, err := os.ReadFile("../" + file + ".regex")
		if err != nil || "(?i)"+string(pattern) != p.rules[idx].regex.String() {
			t.Fatal(file)
		}
	}
	count := 0
	for want, phrases := range map[string][]string{
		"jarvis_spotify_tv_aliases": {"включи ди-джея", "включи ди-джея", "диджея", "дневной плейлист", "дневной плейлист", "включи любимые треки", "любимые треки", "включи избранные песни", "стоп", "пауза", "выключи музыку", "дальше", "следующий", "переключи трек", "переключи трек", "пропусти", "пропусти трек", "скип", "назад", "предыдущий", "предыдущий трек", "верни трек"},
		"yandex_services":           {"громче", "погромче", "сделай громче", "прибавь громкость", "тише", "потише", "сделай тише", "убавь громкость", "который сейчас час?", "что было дальше?", "не включай музыку", "скажи прогноз", "погода", "напомни про таймер", "радио", "песню", "включи будильник", "сколько времени", "день недели", "погоду", "как называется этот трек"},
		"jarvis_default":            {"кто говорит громче", "кто такой диджей", "вернись назад", "что дальше", "почему стало тише", "скажи погромче или тише", "шаг назад", "расскажи про архимеда громче", "не пропусти", "переключи канал", "назад в будущее", "книга громче тишины"},
		"yandex_smart_home":         {"включи свет"},
	} {
		for _, phrase := range phrases {
			for _, text := range []string{phrase, strings.ToUpper(phrase), "Джарвис, " + phrase, "  " + phrase + "  "} {
				d := p.Preview(text)
				if d.Rule != want || want == "jarvis_spotify_tv_aliases" && d.Route != "llm" || want == "yandex_services" && d.Route != "yandex" {
					t.Errorf("%q route=%s rule=%s want=%s", text, d.Route, d.Rule, want)
				}
				count++
			}
		}
	}
	t.Log(count, "cases with 12 bridge rules")
	for _, phrase := range []string{"дальше", "назад", "громче", "тише", "что было дальше", "кто говорит громче", "который сейчас час?"} {
		d := p.Preview(phrase)
		t.Logf("%s -> %s %s", phrase, d.Route, d.Rule)
	}
}
