package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	j2 "encoding/json/v2"
	"fmt"
	"jarviscontrol/opt"
	"jarviscontrol/rule"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

type bridgeView struct {
	Routing  rule.RoutingConfig `json:"routing"`
	External Ext                `json:"external_tts"`
	Log      struct {
		Enabled bool `json:"enabled"`
	} `json:"conversation_log"`
}
type Ext struct {
	Enabled bool `json:"enabled"`
	Replace bool `json:"replace_yandex_tts"`
	Timeout int  `json:"timeout_ms"`
	Max     int  `json:"max_chars"`
	Budget  int  `json:"buffered_reply_ms"`
}
type Voice struct {
	Voice  string  `json:"voice"`
	Length float64 `json:"length_scale"`
	Noise  float64 `json:"noise_scale"`
	Width  float64 `json:"noise_w"`
}
type Policy struct {
	Primary  int    `json:"primary_timeout_s"`
	Budget   int    `json:"voice_budget_ms"`
	Effort   string `json:"think_reasoning_effort"`
	Sticky   int    `json:"profanity_sticky_turns"`
	Direct   bool   `json:"route_profanity_to_think"`
	Fallback bool   `json:"profanity_fallback_to_think"`
}
type Language struct {
	Profanity string `json:"profanity"`
	Openings  int    `json:"openings"`
	Jokes     int    `json:"jokes"`
	Address   string `json:"address"`
}
type VisualRule struct {
	Name     string   `json:"name"`
	Route    string   `json:"route"`
	Disabled bool     `json:"disabled"`
	Priority bool     `json:"priority"`
	Regex    string   `json:"regex"`
	Any      []string `json:"contains_any"`
}
type Rules struct {
	Eco   bool         `json:"eco"`
	Items []VisualRule `json:"rules"`
}

var permittedRules = []string{"jarvis_spotify_tv_aliases", "jarvis_think", "yandex_services", "jarvis_local_playback", "jarvis_local_playback_bare", "ask_llm_slysh", "glagol_say_repeat", "glagol_bluetooth_control", "smarttube_voice", "ask_llm_podskazhi", "yandex_smart_home", "jarvis_default"}

// Reject any material that looks like authentication or a pasted history even in admin-authored prompts.
var confidential = regexp.MustCompile(`(?i)authorization\s*[:=]|bearer\s+[a-zA-Z0-9._+=/-]{7,}|basic\s+[a-zA-Z0-9._+=/-]{7,}|(?:api[_-]?key|access[_-]?token|refresh[_-]?token|password|secret|cookie|private[_-]?key|auth[_-]?key|GIGACHAT_AUTH_KEY|DEEPSEEK_API_KEY|recent_openings|recent_jokes)["']?\s*[:=]|-----BEGIN [A-Z ]*PRIVATE|(?:sk-|gh[pousr]_|github_pat_)[a-zA-Z0-9_-]{12,}|[a-f0-9]{64}|[a-z0-9+/_-]{72,}|native_route_decision`)

func safeText(b string) bool {
	return utf8.ValidString(b) && !strings.ContainsRune(b, 0) && !confidential.MatchString(b)
}
func bridgeDoc(b []byte) (bridgeView, error) {
	var v bridgeView
	v.Routing = rule.DefaultRoutingConfig()
	if !jsonValid(b) || j2.Unmarshal(b, &v) != nil || len(v.Routing.Rules) != 12 || v.Log.Enabled || v.Routing.ClassifierEnabled() || v.Routing.Refusal.Enabled {
		return v, errInvalid
	}
	if _, e := rule.CompileRouting(v.Routing); e != nil {
		return v, userError("Ошибка схемы или регулярного выражения моста")
	}
	for i, r := range v.Routing.Rules {
		pre := i == 0 || i == 1 || i == 3 || i == 4
		if r.Name != permittedRules[i] || (r.Route != "llm" && r.Route != "yandex") || pre != (r.SystemPrompt != "") || ((i == 0 || i == 3 || i == 4) && !strings.Contains(r.SystemPrompt, "JARVIS_LOCAL_EXEC")) {
			return v, errInvalid
		}
		if len(r.Match.ContainsAllGroups)+len(r.Match.StartsWithAny)+len(r.Match.ContainsNone) > 0 || !safeText(r.Match.Regex) || !safeText(strings.Join(r.Match.ContainsAny, "\n")) {
			return v, errInvalid
		}
	}
	return v, nil
}
func asRules(b bridgeView) Rules {
	var x Rules
	x.Eco = b.Routing.DefaultRoute == "yandex"
	for _, v := range b.Routing.Rules {
		x.Items = append(x.Items, VisualRule{v.Name, v.Route, v.Disabled, v.SystemPrompt != "", v.Match.Regex, v.Match.ContainsAny})
	}
	return x
}
func knownEffort(s string) bool {
	switch s {
	case "none", "low", "medium", "high", "":
		return true
	}
	return false
}
func validPolicy(v Policy) bool {
	return v.Primary >= 2 && v.Primary <= 30 && v.Budget >= 5000 && v.Budget <= 45000 && v.Primary*1000 <= v.Budget && v.Sticky >= 0 && v.Sticky <= 100 && knownEffort(v.Effort)
}
func validLanguage(s string) bool {
	switch s {
	case "mirror", "off", "contextual", "free":
		return true
	}
	return false
}
func validVoice(v Voice) bool {
	return (v.Voice == "puriso" || v.Voice == "dmitri") && v.Length >= .8 && v.Length <= 1.4 && v.Noise >= 0 && v.Noise <= 1.2 && v.Width >= 0 && v.Width <= 1.2
}
func validExternal(x Ext) bool {
	return x.Max >= 136 && x.Max <= 480 && x.Timeout >= 1000 && x.Timeout <= 5500 && x.Budget >= x.Timeout && x.Budget <= 14000
}
func project(k string, b []byte) (json.RawMessage, error) {
	if strings.HasPrefix(k, "persona-") && resourceName(k) {
		if len(b) > 64<<10 || len(strings.TrimSpace(string(b))) == 0 || !safeText(string(b)) {
			return nil, userError("Пустой, слишком длинный или содержащий секреты промпт")
		}
		return json.Marshal(string(b))
	}
	if !jsonValid(b) {
		return nil, errInvalid
	}
	switch k {
	case "rules", "external":
		v, e := bridgeDoc(b)
		if e != nil {
			return nil, e
		}
		if k == "rules" {
			return json.Marshal(asRules(v))
		}
		if !validExternal(v.External) {
			return nil, errInvalid
		}
		return json.Marshal(v.External)
	case "options":
		v, e := options.Parse(b, options.All)
		if e != nil {
			return nil, userError("Проверьте время, произношение, допустимые фразы и границы предпросмотра")
		}
		v.Display, v.Ring = nil, nil
		return json.Marshal(v)
	case "display":
		v, e := displayDoc(b)
		if e != nil {
			return nil, e
		}
		return json.Marshal(v.config)
	case "studio", "addons", "audio":
		v, e := addonDoc(k, b)
		if e != nil {
			return nil, e
		}
		return json.Marshal(v)
	case "nodes":
		v, e := parseNodes(b)
		if e != nil {
			return nil, e
		}
		return json.Marshal(v)
	case "language":
		var st struct {
			Profanity string
			Address   string            `json:"last_addressing"`
			Jokes     []json.RawMessage `json:"recent_jokes"`
			Openings  []json.RawMessage `json:"recent_openings"`
		}
		if json.Unmarshal(b, &st) != nil || !validLanguage(st.Profanity) || len(st.Jokes) > 5 || len(st.Openings) > 8 {
			return nil, errInvalid
		}
		switch st.Address {
		case "сэр", "хозяин", "босс", "шеф", "":
		default:
			st.Address = ""
		}
		return json.Marshal(Language{st.Profanity, len(st.Openings), len(st.Jokes), st.Address})
	case "policy":
		var p Policy
		var m struct {
			Primary string `json:"primary_model"`
			Think   string `json:"think_model"`
		}
		if json.Unmarshal(b, &p) != nil || json.Unmarshal(b, &m) != nil || !validPolicy(p) || m.Primary != "GigaChat-2-Pro" || m.Think != "deepseek/deepseek-v4.1-flash-1214" {
			return nil, errInvalid
		}
		return json.Marshal(p)
	case "voice":
		var v Voice
		var m struct {
			Models  map[string]struct{ Path string }
			Threads int
			Port    int
		}
		if json.Unmarshal(b, &v) != nil || json.Unmarshal(b, &m) != nil || !validVoice(v) || m.Port != 18095 || m.Threads != 4 || len(m.Models) != 2 {
			return nil, errInvalid
		}
		for k, name := range map[string]string{"puriso": "ru_puriso2-medium.onnx", "dmitri": "ru_RU-dmitri-medium.onnx"} {
			p := m.Models[k].Path
			if !strings.HasPrefix(p, "packages/") || !strings.HasSuffix(p, "/"+name) || strings.Contains(p, "..") {
				return nil, errPerm
			}
		}
		return json.Marshal(v)
	}
	return nil, errLimits
}
func requireExact(b []byte, dst any) bool {
	if !strict(b, dst) {
		return false
	}
	// Reject missing fields, case variants, null scalar values and type coercion.
	c, _ := json.Marshal(dst)
	var a, z any
	return json.Unmarshal(b, &a) == nil && json.Unmarshal(c, &z) == nil && reflect.DeepEqual(a, z)
}
func guestOn(b []byte) bool {
	v, e := options.Parse(b, options.All)
	return e == nil && v.Guest.Enabled
}
func followGuest(bridge []byte, guest bool) ([]byte, bool, error) {
	var m, f rawMap
	var v struct {
		Enabled bool `json:"enabled"`
		Guest   bool `json:"guest_mode"`
	}
	if json.Unmarshal(bridge, &m) != nil || m == nil {
		return nil, false, errInvalid
	}
	if len(m["voice_followups"]) == 0 {
		return nil, false, nil
	}
	if json.Unmarshal(m["voice_followups"], &v) != nil || json.Unmarshal(m["voice_followups"], &f) != nil {
		return nil, false, errInvalid
	}
	if f == nil || v.Guest == guest {
		return nil, v.Enabled, nil
	}
	f["guest_mode"] = packed(guest)
	m["voice_followups"] = packed(f)
	return packed(m), v.Enabled, nil
}
func packed(v any) []byte { b, _ := json.MarshalIndent(v, "", "  "); return append(b, '\n') }
func merge(m rawMap, v any) {
	var f rawMap
	json.Unmarshal(packed(v), &f)
	for k, x := range f {
		m[k] = x
	}
}
func patch(k string, old, input []byte) ([]byte, error) {
	if !jsonValid(input) {
		return nil, errData
	}
	if strings.HasPrefix(k, "persona-") && resourceName(k) {
		var v string
		if !strict(input, &v) {
			return nil, errData
		}
		if !safeText(v) || len(strings.TrimSpace(v)) < 1 || len(v) > 65535 {
			return nil, userError("Проверьте размер промпта и отсутствие приватных данных")
		}
		return []byte(v), nil
	}
	var fields, m rawMap
	if json.Unmarshal(input, &fields) != nil || fields == nil {
		return nil, errData
	}
	if addonKey(k) {
		return addonFull(k, input)
	}
	if k == "nodes" {
		v, e := parseNodes(input)
		if e != nil {
			return nil, e
		}
		return packed(v), nil
	}
	if json.Unmarshal(old, &m) != nil || m == nil {
		return nil, errInvalid
	}
	switch k {
	case "options":
		v, e := options.Parse(input, options.All)
		if e != nil {
			return nil, userError("Недопустимые настройки. Проверьте время, макросы и словарь")
		}
		live, e := options.Parse(old, options.All)
		if e != nil || v.Display != nil || v.Ring != nil {
			return nil, errInvalid
		}
		v.Display, v.Ring = live.Display, live.Ring
		return packed(v), nil
	case "display":
		return patchDisplay(old, input)
	case "language":
		var v struct {
			Profanity string `json:"profanity"`
		}
		if !requireExact(input, &v) || !validLanguage(v.Profanity) {
			return nil, errData
		}
		merge(m, v)
	case "policy":
		var v Policy
		if !requireExact(input, &v) {
			return nil, errData
		}
		if !validPolicy(v) {
			return nil, userError("Проверьте бюджет времени, режим рассуждения и длительность зеркала")
		}
		merge(m, v)
	case "voice":
		var v Voice
		if !requireExact(input, &v) {
			return nil, errData
		}
		if !validVoice(v) {
			return nil, userError("Неизвестный голос или неверный диапазон настроек")
		}
		merge(m, v)
	case "external":
		var v Ext
		var f rawMap
		if !requireExact(input, &v) {
			return nil, errData
		}
		if !validExternal(v) || json.Unmarshal(m["external_tts"], &f) != nil || f == nil {
			return nil, userError("Неверные лимиты синтеза")
		}
		merge(f, v)
		m["external_tts"] = packed(f)
	case "rules":
		var v Rules
		cfg, e := bridgeDoc(old)
		if e != nil {
			return nil, errInvalid
		}
		if !requireExact(input, &v) || len(v.Items) != 12 {
			return nil, errData
		}
		var f rawMap
		var rows []rawMap
		if json.Unmarshal(m["routing"], &f) != nil || json.Unmarshal(f["rules"], &rows) != nil || len(rows) != 12 {
			return nil, errInvalid
		}
		for i, r := range v.Items {
			prev := asRules(cfg).Items[i]
			if r.Name != prev.Name || r.Disabled != prev.Disabled || r.Priority != prev.Priority || r.Route != prev.Route || !reflect.DeepEqual(r.Any, prev.Any) {
				return nil, errLimits
			}
			if r.Regex != prev.Regex {
				if r.Priority || i == 10 || i == 11 {
					return nil, userError("Защищённое правило")
				}
				if len(r.Regex) > 6000 || r.Regex == "" || !safeText(r.Regex) {
					return nil, errData
				}
				if _, e := regexp.Compile("(?i)" + r.Regex); e != nil {
					return nil, userError("Ошибка регулярного выражения в правиле " + strconv.Itoa(i))
				}
				var match rawMap
				if json.Unmarshal(rows[i]["match"], &match) != nil {
					return nil, errInvalid
				}
				match["regex"] = packed(r.Regex)
				rows[i]["match"] = packed(match)
			}
		}
		if v.Eco != (cfg.Routing.DefaultRoute == "yandex") {
			dst := "llm"
			if v.Eco {
				dst = "yandex"
			}
			f["default_route"] = packed(dst)
			rows[11]["route"] = packed(dst)
			for _, i := range []int{5, 8, 9} {
				rows[i]["disabled"] = packed(v.Eco)
			}
		}
		f["rules"] = packed(rows)
		m["routing"] = packed(f)
		candidate, e := bridgeDoc(packed(m))
		if e != nil {
			return nil, e
		}
		if e = criticalMatrix(candidate.Routing); e != nil {
			return nil, e
		}
	default:
		return nil, errLimits
	}
	return packed(m), nil
}

//go:embed corpus.json
var corpus []byte

func cases(c rule.RoutingConfig) (int, int, error) {
	var groups []struct{ Rows [][2]string }
	if json.Unmarshal(corpus, &groups) != nil {
		return 0, 0, errInvalid
	}
	p, e := rule.CompileRouting(c)
	if e != nil {
		return 0, 0, errInvalid
	}
	seen := map[string]bool{}
	total := 0
	for _, g := range groups {
		for _, pair := range g.Rows {
			i, e := strconv.Atoi(pair[1])
			if e != nil || i < 0 || i >= len(c.Rules) {
				return 0, 0, errInvalid
			}
			got := p.DecideStatic(pair[0])
			if got.Rule != c.Rules[i].Name || got.Route != c.Rules[i].Route {
				return total, len(seen), userError("Матрица маршрутизации расходится на строке " + strconv.Itoa(total+1))
			}
			seen[got.Rule] = true
			total++
		}
	}
	return total, len(seen), nil
}
func matrixTest(c rule.RoutingConfig) error {
	a, b, e := cases(c)
	if e != nil || a != 822 || b != 12 {
		return errInvalid
	}
	p, _ := rule.CompileRouting(c)
	fmt.Printf("dry_run=%d/%d rules=%d revision=%s api=0\n", a, a, b, p.Revision())
	return nil
}
func criticalMatrix(c rule.RoutingConfig) error {
	p, e := rule.CompileRouting(c)
	if e != nil {
		return errInvalid
	}
	for i, txts := range map[int][]string{0: {"включи ди-джея", "дальше", "назад", "стоп", "дневной плейлист", "любимые треки"}, 1: {"подумай, который сейчас час"}, 2: {"какая погода", "поставь таймер на минуту", "который сейчас час", "не включай музыку", "громче", "тише"}, 10: {"какая температура в спальне"}, 11: {"кто такой диджей", "кто говорит громче"}} {
		for _, text := range txts {
			if p.DecideStatic(text).Rule != permittedRules[i] {
				return userError("Изменение нарушает обязательный маршрут №" + strconv.Itoa(i))
			}
		}
	}
	return nil
}
func (n *Node) dry(q Request) Reply {
	var x struct {
		Text  string `json:"text"`
		Draft *Rules `json:"draft,omitempty"`
	}
	if !strict(q.Data, &x) || len(x.Text) > 1152 || strings.TrimSpace(x.Text) == "" || !safeText(x.Text) {
		return outcome(errInvalid)
	}
	d, e := n.store.read("rules")
	if e != nil {
		return outcome(e)
	}
	full := d.Full
	if x.Draft != nil {
		b, _ := json.Marshal(x.Draft)
		full, e = patch("rules", full, b)
		if e != nil {
			return outcome(e)
		}
	}
	cfg, e := bridgeDoc(full)
	if e != nil {
		return outcome(e)
	}
	p, e := rule.CompileRouting(cfg.Routing)
	if e != nil {
		return outcome(errInvalid)
	}
	r := p.DecideStatic(x.Text)
	idx := -1
	for i, v := range permittedRules {
		if v == r.Rule {
			idx = i
		}
	}
	provider := "Яндекс"
	opts, err := n.store.read("options")
	var o options.Config
	if err == nil {
		json.Unmarshal(opts.Public, &o)
	}
	pol, _ := n.store.read("policy")
	var policy Policy
	json.Unmarshal(pol.Public, &policy)
	lang, _ := n.store.read("language")
	var state Language
	json.Unmarshal(lang.Public, &state)
	v, think := StripThink(x.Text)
	if r.Route == "llm" {
		_, local := o.Local(x.Text)
		switch {
		case strings.Contains(r.SystemPrompt, "JARVIS_LOCAL_EXEC") || spotifyAction(x.Text) != 0:
			provider = "JARVIS_LOCAL_EXEC"
		case v == "" && think:
			provider = "Локальное уточнение"
		case !think && local:
			provider = "Локальная реплика"
		case think || (!o.Guest.Enabled && state.Profanity == "mirror" && containsProfanity(v) && policy.Direct):
			provider = "DeepSeek V4.1 Flash"
		default:
			provider = "GigaChat-2-Pro"
		}
	}
	return done(object{"rule": r.Rule, "route": r.Route, "index": idx, "provider": provider, "revision": p.Revision(), "draft": !bytes.Equal(full, d.Full), "api_calls": 0})
}
