package preview

import (
	"regexp"
	"strings"
)

type RouteDecision struct {
	prepared     bool
	SystemPrompt string `json:"-"`
	Route        string `json:"route"`
	Rule         string `json:"rule,omitempty"`
	Source       string `json:"source"`
}
type compiledRule struct {
	name, route       string
	systemPrompt      string
	any, none, prefix []string
	groups            [][]string
	regex             *regexp.Regexp
}

// RoutingPolicy owns normalized copies. Once compiled it is immutable and safe
// to share across requests and existing WebSocket sessions.
type RoutingPolicy struct {
	rules        []compiledRule
	defaultRoute string

	classifierEnabled               bool
	refusalEnabled                  bool
	refusalPrefixes, refusalPhrases []string
	revision                        string
}

func containsOne(text string, needles []string) bool {
	for _, s := range needles {
		if strings.Contains(text, s) {
			return true
		}
	}
	return false
}
func matchRule(lower, text string, r compiledRule) bool {
	if len(r.any) > 0 && !containsOne(lower, r.any) {
		return false
	}
	if containsOne(lower, r.none) {
		return false
	}
	for _, group := range r.groups {
		if !containsOne(lower, group) {
			return false
		}
	}
	if len(r.prefix) > 0 {
		matched := false
		for _, prefix := range r.prefix {
			if strings.HasPrefix(lower, prefix) {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	if r.regex != nil && !r.regex.MatchString(text) {
		return false
	}
	return true
}

func (p *RoutingPolicy) match(text string) (RouteDecision, bool) {
	lower := strings.ToLower(text)
	for _, r := range p.rules {
		if matchRule(lower, text, r) {
			return RouteDecision{Route: r.route, Rule: r.name, Source: "rule", SystemPrompt: r.systemPrompt}, true
		}
	}
	return RouteDecision{}, false
}

func (p *RoutingPolicy) matchPromptRule(text string) (RouteDecision, bool) {
	lower := strings.ToLower(text)
	for _, r := range p.rules {
		if r.systemPrompt == "" {
			continue
		}
		if matchRule(lower, text, r) {
			return RouteDecision{Route: r.route, Rule: r.name, Source: "rule", SystemPrompt: r.systemPrompt}, true
		}
	}
	return RouteDecision{}, false
}

func (p *RoutingPolicy) Revision() string { return p.revision }

// Preview evaluates only static rules and the configured default. It never
// calls a classifier, touches dialogue state or executes the selected handler.
// Route=classify means that a real request would still need classification.
func (p *RoutingPolicy) Preview(text string) RouteDecision {
	if decision, ok := p.match(text); ok {
		return decision
	}
	if p.classifierEnabled {
		return RouteDecision{Route: "classify", Source: "default"}
	}
	return RouteDecision{Route: p.defaultRoute, Source: "default"}
}
func originalPolicy() RoutingPolicy {
	return RoutingPolicy{classifierEnabled: true, rules: []compiledRule{
		{name: "jarvis_spotify_tv_aliases", route: "llm", regex: regexp.MustCompile("(?i)" + "^\\s*(?:джарвис[,\\s.!?:;]+)?(?:пожалуйста[,\\s.!?:;]+)?(?:((?:включи\\s+)?(?:ди[- ‐‑–]?джея|(?:ai\\s+)?dj))|(включи\\s+(?:музыку|spotify|спотифай)|дневной\\s+плейлист)|(включи\\s+(?:мои\\s+)?(?:понравившиеся|любимые|избранные)(?:\\s+(?:треки|песни))?|любимые\\s+треки)|(включи\\s+синтез(?:\\s+(?:userone|юзерван)\\s+(?:и\\s+)?(?:usertwo|юзерту))?)|(стоп(?:\\s+(?:музыку|spotify|спотифай))?|пауза|поставь\\s+на\\s+паузу|приостанови|(?:останови|выключи)\\s+(?:музыку|spotify|спотифай))|(?:(?:spotify|спотифай)[,\\s:-]+)?(?:(дальше|следующий(?:\\s+трек)?|переключи\\s+трек|пропусти(?:\\s+трек)?|скип)|(назад|предыдущий(?:\\s+трек)?|верни\\s+трек))(?:\\s+(?:в\\s+)?(?:spotify|спотифа[йея]))?)[,\\s.!?:;]*$")},
		{name: "jarvis_local_playback", route: "llm", regex: regexp.MustCompile("(?i)" + "^\\s*(?:(?:алиса|джарвис)[,\\s.!?:;]+)?(?:пожалуйста[,\\s.!?:;]+)?(?:(?:поставь(?:те)?|поставить)?\\s*(?:на\\s+)?(?:пауза|паузу|продолжи(?:ть|те)?|возобнови(?:ть)?|дальше|следующ(?:ий|ее|ая)|предыдущ(?:ий|ее|ая)|стоп|останови(?:ть|те)?|выключи(?:ть)?|прекрати(?:ть)?)\\s+(?:музыку\\s+)?(?:в\\s+)?(?:спотифа[йяе]|spotify)|(?:спотифа[йяе]|spotify)[,:\\s-]*(?:(?:поставь(?:те)?\\s+)?(?:на\\s+)?(?:паузу?|продолжи(?:ть|те)?|возобнови(?:ть)?|дальше|следующ(?:ий|ее|ая)|предыдущ(?:ий|ее|ая)|стоп|останови(?:ть|те)?|выключи(?:ть)?|прекрати(?:ть)?)|что\\s+(?:играет|за\\s+трек|звучит))|что\\s+(?:играет|за\\s+трек|звучит)\\s+(?:в\\s+)?(?:спотифа[йяе]|spotify))[,\\s.!?:;]*$")},
		{name: "jarvis_local_playback_bare", route: "llm", regex: regexp.MustCompile("(?i)" + "^\\s*(?:(?:алиса|джарвис)[,\\s.!?:;]+)?(?:пожалуйста[,\\s.!?:;]+)?(?:пауза|поставь\\s+на\\s+паузу|(?:продолжи|возобнови)(?:\\s+(?:музыку|воспроизведение|песню|трек))?|что\\s+играет)[,\\s.!?:;]*$")},
		{name: "ask_llm_slysh", route: "llm", regex: regexp.MustCompile("(?i)" + "^\\s*(?:(?:алиса|джарвис)[,\\s.!?:;]+)?(?:пожалуйста[,\\s.!?:;]+)?слышь?(?:[\\s,.:;!?]+[\\s\\S]*|$)")},
		{name: "glagol_say_repeat", route: "yandex", regex: regexp.MustCompile("(?i)" + "(?i)^\\s*(?:(?:алиса|джарвис)[,\\s.!?:;]+)?(?:пожалуйста[,\\s.!?:;]+)?повтори\\s+за\\s+мной(?:[\\s,.:;!?]+[\\s\\S]*|$)")},
		{name: "glagol_bluetooth_control", route: "yandex", regex: regexp.MustCompile("(?i)" + "(?i)^\\s*(?:(?:алиса|джарвис)[,\\s.!?:;]+)?(?:пожалуйста[,\\s.!?:;]+)?(?:включи|выключи|отключи)\\s+(?:блютуз|блютус|bluetooth)(?:[\\s,.:;!?]+(?:пожалуйста|колонк[уеа]?|на\\s+колонке)[\\s,.:;!?]*|[\\s,.:;!?]*)$")},
		{name: "smarttube_voice", route: "llm", regex: regexp.MustCompile("(?i)" + "(?i)^\\s*(?:(?:алиса|джарвис)[,\\s]+)?(?:пожалуйста[,\\s]+)?(?:(?:включи|найди|открой|поставь|запусти|переключи|перемотай|пауза|стоп|продолжи|следующ[ее|ий|ая]+|предыдущ[ее|ий|ая]+|что\\s+играет|какое\\s+видео|статус).*?(?:ютуб[а-я]*|youtube|смарттьюб[а-я]*|smarttube)|(?:ютуб[а-я]*|youtube|смарттьюб[а-я]*|smarttube).*?(?:включи|найди|открой|поставь|запусти|переключи|перемотай|пауза|стоп|продолжи|следующ[ее|ий|ая]+|предыдущ[ее|ий|ая]+|что\\s+играет|какое\\s+видео|статус)).*$")},
		{name: "ask_llm_podskazhi", route: "llm", regex: regexp.MustCompile("(?i)" + "^\\s*(?:(?:алиса|джарвис)[,\\s]+)?(?:пожалуйста[,\\s]+)?подскажи(?:-ка)?(?:[\\s:,].*|[?!.]*)$")},
		{name: "yandex_services", route: "yandex", regex: regexp.MustCompile("(?i)" + "(?:погода|погоду|прогноз|таймер|будильник|музыку|радио|песню|трек|который сейчас час|сколько времени|день недели)|^\\s*(?:джарвис[,\\s.!?:;]+)?(?:пожалуйста[,\\s.!?:;]+)?(?:(?:громче|погромче|сделай\\s+громче|прибавь\\s+громкость|тише|потише|сделай\\s+тише|убавь\\s+громкость)|что\\s+было\\s+дальше)[,\\s.!?:;]*$")},
		{name: "yandex_smart_home", route: "yandex", any: []string{"свет", "лампа", "лампу", "лампы", "люстра", "люстру", "люстры", "розетка", "розетку", "розетки", "выключатель", "подсветка", "подсветку", "яркость", "температура", "влажность"}},
	}}
}
