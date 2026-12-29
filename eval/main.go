package main

import (
	"bufio"
	"encoding/json/v2"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"

	"jarviscontrol/rule"
)

const (
	publicRevision = "387c357c12e99ddc"
	liveRevision   = "742a1af71b2b23f3"
	publicConfig   = "../control-ui/src/testdata/routing.json"
	liveConfigEnv  = "JARVIS_EVAL_LIVE_CONFIG"
)

type decision struct {
	Rule  string `json:"rule"`
	Route string `json:"route"`
}

type sample struct {
	ID     string   `json:"id"`
	Group  string   `json:"group"`
	Text   string   `json:"text"`
	Expect decision `json:"expect"`
	Source string   `json:"source"`
}

var (
	labelRE = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.\-]{0,62}$`)
	piiRE   = regexp.MustCompile(`(?i)[a-z0-9._%+-]+@[a-z0-9.-]+\.[a-z]{2,}|(?:\+\d[ ()-]*)?(?:\d[ ()-]*){10,}|/(?:Users|home)/[^ /]+/|\b[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}\b`)
	ipRE    = regexp.MustCompile(`\b\d{1,3}(?:\.\d{1,3}){3}\b`)
)

var classes = map[string]string{
	"yandex_services": "yandex", "smart_home": "yandex", "bluetooth": "yandex", "repeat": "yandex",
	"local_playback": "llm", "tv_video": "llm", "assistant": "llm", "compound": "", "unclear": "",
}

func ruleClass(name string) string {
	switch name {
	case "yandex_services":
		return "yandex_services"
	case "yandex_smart_home":
		return "smart_home"
	case "glagol_bluetooth_control":
		return "bluetooth"
	case "glagol_say_repeat":
		return "repeat"
	case "jarvis_spotify_tv_aliases", "jarvis_local_playback", "jarvis_local_playback_bare":
		return "local_playback"
	case "smarttube_voice":
		return "tv_video"
	case "jarvis_think", "ask_llm_slysh", "ask_llm_podskazhi", "jarvis_default", "":
		return "assistant"
	default:
		return "other"
	}
}

func (d decision) valid(gold bool) bool {
	if gold {
		route, ok := classes[d.Rule]
		return ok && d.Route == route
	}
	return labelRE.MatchString(d.Rule) && (d.Route == "home" || d.Route == "llm" || d.Route == "yandex" || d.Route == "smarttube")
}

func ambiguousRepeat(s sample) bool {
	return s.Expect.Rule == "repeat" && !strings.Contains(key(s.Text), "повтори за мной")
}

func key(text string) string {
	return strings.Join(strings.FieldsFunc(strings.ReplaceAll(strings.ToLower(text), "ё", "е"), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r) && !unicode.IsMark(r)
	}), " ")
}

func privatePattern(s string) bool {
	if piiRE.MatchString(s) {
		return true
	}
	for _, ip := range ipRE.FindAllString(s, -1) {
		if !strings.HasPrefix(ip, "192.0.2.") && !strings.HasPrefix(ip, "198.51.100.") && !strings.HasPrefix(ip, "203.0.113.") {
			return true
		}
	}
	return false
}

func readCorpus(paths []string, gold bool, visit func(sample)) (int, error) {
	ids, texts := map[string]bool{}, map[string]sample{}
	var rows int
	for _, path := range paths {
		f, err := os.Open(path)
		if err != nil {
			return 0, errors.New("не удалось открыть корпус")
		}
		err = scanCorpus(f, filepath.Base(path), ids, texts, gold, func(s sample) { rows++; visit(s) })
		f.Close()
		if err != nil {
			return 0, err
		}
	}
	return rows, nil
}

func scanCorpus(r io.Reader, file string, ids map[string]bool, texts map[string]sample, gold bool, visit func(sample)) error {
	sc := bufio.NewScanner(r)
	for line := 1; sc.Scan(); line++ {
		var s sample
		if err := json.Unmarshal(sc.Bytes(), &s, json.RejectUnknownMembers(true)); err != nil {
			return fmt.Errorf("%s:%d: неверная строка JSONL", file, line)
		}
		if !labelRE.MatchString(s.ID) || strings.TrimSpace(s.Group) == "" || len(s.Group) > 160 || !s.Expect.valid(gold) || len(s.Source) == 0 || len(s.Source) > 160 {
			return fmt.Errorf("%s:%d: неверные метки", file, line)
		}
		k := key(s.Text)
		if k == "" || len(s.Text) > 1152 || strings.ContainsFunc(s.Text+s.Source+s.Group, unicode.IsControl) || privatePattern(s.Text) || privatePattern(s.Source) || privatePattern(s.Group) {
			return fmt.Errorf("%s:%d: пустой, недопустимый или похожий на личные данные текст", file, line)
		}
		if ids[s.ID] {
			return fmt.Errorf("%s:%d: повтор идентификатора %s", file, line, s.ID)
		}
		ids[s.ID] = true
		if prior, ok := texts[k]; ok {
			if prior.Expect != s.Expect {
				return fmt.Errorf("%s:%d: конфликт меток у %s и %s", file, line, prior.ID, s.ID)
			}
			return fmt.Errorf("%s:%d: повтор фразы у %s и %s", file, line, prior.ID, s.ID)
		}
		texts[k] = s
		visit(s)
	}
	return sc.Err()
}

func loadPolicy() (*rule.RoutingPolicy, int, bool, error) {
	path, revision := publicConfig, publicRevision
	livePath := os.Getenv(liveConfigEnv)
	if livePath != "" {
		path, revision = livePath, liveRevision
	}
	live := livePath != ""
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, 0, live, errors.New("не удалось прочитать конфигурацию")
	}
	var c struct {
		Routing *rule.RoutingConfig `json:"routing"`
	}
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, 0, live, errors.New("некорректная конфигурация")
	}
	if c.Routing == nil {
		c.Routing = new(rule.RoutingConfig)
		if err := json.Unmarshal(b, c.Routing); err != nil {
			return nil, 0, live, errors.New("некорректная конфигурация маршрутизации")
		}
	}
	p, err := rule.CompileRouting(*c.Routing)
	if err != nil || len(c.Routing.Rules) != 12 || p.Revision() != revision {
		return nil, 0, live, errors.New("конфигурация не соответствует ожидаемым 12 правилам и ревизии")
	}
	return p, len(c.Routing.Rules), live, nil
}

func runSuite(suite string, paths []string, p *rule.RoutingPolicy, rules, minimum int, live, show, strict bool) (bool, error) {
	if len(paths) == 0 {
		var err error
		paths, err = filepath.Glob("corpus/" + suite + "/*.ndjson")
		if err != nil || len(paths) == 0 {
			return false, fmt.Errorf("корпус %s не найден", suite)
		}
	}
	gold := suite == "gold"
	var compound, unclear, routeMatches, ruleMatches, scored, ambiguous, routeWithoutAmbiguous, classWithoutAmbiguous int
	covered := make(map[string]bool)
	var details []string
	rows, err := readCorpus(paths, gold, func(s sample) {
		if gold && s.Expect.Route == "" {
			if s.Expect.Rule == "compound" {
				compound++
			} else {
				unclear++
			}
			return
		}
		scored++
		got := p.DecideStatic(s.Text)
		actual := decision{got.Rule, got.Route}
		if gold {
			actual.Rule = ruleClass(actual.Rule)
		}
		excluded := gold && ambiguousRepeat(s)
		if excluded {
			ambiguous++
		}
		if actual.Route == s.Expect.Route {
			routeMatches++
			if !excluded {
				routeWithoutAmbiguous++
			}
		}
		if actual == s.Expect {
			ruleMatches++
			if !excluded {
				classWithoutAmbiguous++
			}
			covered[got.Rule] = true
		} else if !live && show {
			details = append(details, fmt.Sprintf("%s\t%s\t%s\t%s\t%s\t%s", s.ID, s.Expect.Rule, s.Expect.Route, actual.Rule, actual.Route, got.Rule))
		}
	})
	if err != nil {
		if live {
			return false, errors.New("ошибка валидации корпуса")
		}
		return false, err
	}
	if !live {
		fmt.Printf("revision=%s ", p.Revision())
	}
	fmt.Printf("suite=%s unique=%d scored=%d compound=%d unclear=%d matched_route=%d matched_rule_or_class=%d mismatches=%d verified_rules=%d api_calls=0\n", suite, rows, scored, compound, unclear, routeMatches, ruleMatches, scored-ruleMatches, len(covered))
	if gold {
		fmt.Printf("suite=gold_without_ambiguous_repeat ambiguous_repeat=%d scored=%d matched_route=%d matched_class=%d\n", ambiguous, scored-ambiguous, routeWithoutAmbiguous, classWithoutAmbiguous)
	}
	for _, detail := range details {
		fmt.Println(detail)
	}
	if gold {
		return scored > 0 && (!strict || ruleMatches == scored), nil
	}
	return rows >= minimum && len(covered) == rules && ruleMatches == scored, nil
}

func run() (bool, error) {
	minimum := flag.Int("min", 2000, "минимум различных фраз в snapshot")
	suite := flag.String("suite", "all", "snapshot, gold или all")
	strict := flag.Bool("strict", false, "завершать прогон ошибкой при расхождении в gold")
	show := flag.Bool("details", false, "показать ID и маршруты расхождений публичной фикстуры")
	proposals := flag.Bool("proposals", false, "сравнить локальные предложения без изменения правил")
	proposalSplit := flag.String("proposal-split", "holdout", "срез предложений: train или holdout")
	flag.Parse()
	if *minimum < 0 || (*suite != "snapshot" && *suite != "gold" && *suite != "all") || (*suite == "all" && flag.NArg() != 0) {
		return false, errors.New("укажите snapshot, gold или all; пути допустимы только для одного корпуса")
	}
	p, rules, live, err := loadPolicy()
	if err != nil {
		return false, err
	}
	if *proposals {
		if live || *suite != "all" {
			return false, errors.New("предложения оцениваются только на публичной конфигурации и обоих корпусах")
		}
		return simulateProposals(p, *proposalSplit)
	}
	if *suite != "all" {
		return runSuite(*suite, flag.Args(), p, rules, *minimum, live, *show, *strict)
	}
	snapshotOK, err := runSuite("snapshot", nil, p, rules, *minimum, live, *show, *strict)
	if err != nil {
		return false, err
	}
	goldOK, err := runSuite("gold", nil, p, rules, *minimum, live, *show, *strict)
	return snapshotOK && goldOK, err
}

func main() {
	pass, err := run()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	if !pass {
		os.Exit(1)
	}
}
