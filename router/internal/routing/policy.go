package routing

import (
	"bytes"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
)

const sep = `[\s\p{Z},.:;!?…—–]`
const prefix = `^[\s\p{Z}]*(?:джарвис` + sep + `+)?`
const ThinkPrefix = prefix + `(?:подумай|поразмышляй|спроси[\s\p{Z}]+и[\s.\-]*и)(?:(?:` + sep + `|-\s)+|$)`
const Native = prefix + `(?:пожалуйста` + sep + `+)?(?:(?:скажи|покажи|подскажи|назови)` + sep + `+)?(?:` +
	`(?:сколько (?:сейчас |теперь )?(?:времени|часов)|который (?:сейчас )?час|(?:точное |текущее )?время|какое (?:сейчас |сегодня )?(?:время|число)|(?:время|дата) (?:сейчас|сегодня)|(?:какая |какой )?(?:сегодня |завтра |сейчас )?(?:дата|день(?: недели)?)|день недели|сегодня какое число|какое число сегодня|(?:дата|число|час) сегодня)(?: (?:сегодня|сейчас|в [а-яё -]+))?` +
	`|(?:сделай |чуть |немного |сделай чуть )?(?:по)?(?:громче|тише)(?: на [а-яё0-9 ]+)?|(?:прибавь|убавь|уменьши|увеличь|поставь|сделай|измени|установи) (?:громкость|звук)(?: на [а-яё0-9 ]+)?|громкость(?: [а-яё0-9 ]+)?` +
	`|не\s+включай\s+музыку|что\s+было\s+дальше|радио|песню|как называется этот трек|сколько время|разбуди(?: меня)? (?:в|через) \S.*|засеки (?:пол(?:часа|минуты)|(?:\d+|[а-яё]+) (?:секунд[уы]?|минут[уы]?|час(?:а|ов)?))|хватит|перестань|(?:добавь|запиши) в список покупок \S.*|что (?:в списке покупок|на улице)|список покупок|(?:будет|пойд[её]т) ли дождь|какая температура(?: (?:сейчас|сегодня|завтра|на улице))?|курс (?:доллара|евро|юаня)|(?:сколько|какие) пробки|(?:выключи|включи) звук|без звука|повтори,? что сказал(?:а)?` +
	`)(?:` + sep + `+пожалуйста)?` + sep + `*$` +
	`|(?:^|[^\p{L}\p{N}_])(?:погод(?:а|у|е|ой|ы)|прогноз(?:а|ом|е)?|таймер[а-яё]*|будильник[а-яё]*|напоминани[а-яё]*|напомни(?:те|ть)?|который\s+час|сколько\s+времени)(?:[^\p{L}\p{N}_]|$)`

var Think = regexp.MustCompile("(?i)" + ThinkPrefix)
var Services = regexp.MustCompile("(?i)" + Native)

func StripThink(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if a := Think.FindStringIndex(s); a != nil {
		return strings.TrimSpace(s[a[1]:]), true
	}
	return s, false
}

type object = map[string]any

func Prepare(old []byte, spotify, def string) ([]byte, error) {
	fail := errors.New("bridge_schema")
	if def != "llm" && def != "yandex" {
		return nil, fail
	}
	var cfg object
	d := json.NewDecoder(bytes.NewReader(old))
	d.UseNumber()
	if !json.Valid(old) || d.Decode(&cfg) != nil || cfg["mode"] != "hybrid" {
		return nil, fail
	}
	r, _ := cfg["routing"].(object)
	cl, _ := r["classifier"].(object)
	refusal, _ := r["refusal"].(object)
	logs, _ := cfg["conversation_log"].(object)
	original, _ := r["rules"].([]any)
	if cl == nil || refusal == nil || logs == nil || len(original) < 2 {
		return nil, fail
	}
	named := map[string]object{}
	var rest []any
	for _, item := range original {
		row, _ := item.(object)
		name, _ := row["name"].(string)
		if name == "" || named[name] != nil {
			return nil, fail
		}
		named[name] = row
		switch name {
		case "jarvis_spotify_tv_aliases", "jarvis_think", "yandex_services", "jarvis_default":
			continue
		case "jarvis_local_playback", "jarvis_local_playback_bare":
			prompt, _ := row["system_prompt"].(string)
			if !strings.Contains(prompt, "JARVIS_LOCAL_EXEC") {
				return nil, fail
			}
		case "ask_llm_slysh", "ask_llm_podskazhi":
			// Their streaming prompts are read by name in Engine. They must not
			// outrank native service queries via matchPromptRule.
			delete(row, "system_prompt")
			row["disabled"] = def == "yandex"
		}
		rest = append(rest, row)
	}
	local := named["jarvis_spotify_tv_aliases"]
	m, _ := local["match"].(object)
	prompt, _ := local["system_prompt"].(string)
	if m["regex"] != spotify || local["route"] != "llm" || local["disabled"] == true || !strings.Contains(prompt, "JARVIS_LOCAL_EXEC") || named["yandex_services"] == nil {
		return nil, fail
	}
	think := object{"name": "jarvis_think", "route": "llm", "system_prompt": "JARVIS_THINK", "match": object{"regex": ThinkPrefix}}
	native := object{"name": "yandex_services", "route": "yandex", "match": object{"regex": Native}}
	// Without this last rule the Engine can inherit JARVIS_LOCAL_EXEC from
	// the preceding voice turn, even with its classifier disabled.
	rules := append([]any{local, think, native}, rest...)
	r["rules"] = append(rules, object{"name": "jarvis_default", "route": def, "match": object{"regex": `(?s)^.*\S.*$`}})
	r["default_route"] = def
	cl["enabled"] = false
	refusal["enabled"] = false
	logs["enabled"] = false
	return json.MarshalIndent(cfg, "", "  ")
}
