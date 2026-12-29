package main

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"jarviscontrol/rule"
)

var (
	preamble              = regexp.MustCompile(`(?i)^\s*(?:ну|э[-‐‑–—]э|э{1,5}|ой|короче|слушай)[\s,.:;!?—–]+`)
	homeAlias             = regexp.MustCompile(`^(?:(?:включи|выключи|отключи|погаси|зажги|проверь) (?:ночник|обогреватель|кондиционер|термодатчик|телевизор|смарт тв|лампочку)|(?:ночник|обогреватель|кондиционер|термодатчик|телевизор|смарт тв|лампочку) (?:включи|выключи|отключи|погаси|зажги|проверь))(?: пожалуйста)?$`)
	outdoor               = regexp.MustCompile(`(?:температур[а-я]*|влажност[а-я]*).*(?:на улице|за окном|в горах)|(?:на улице|за окном|в горах).*(?:температур[а-я]*|влажност[а-я]*)`)
	nonHome               = regexp.MustCompile(`(?:^| )(?:почему|светск[а-я]*|светофор[а-я]*|плавлени[а-я]*|кипени[а-я]*|процессор[а-я]*|сервер[а-я]*|алладин[а-я]*|личност[а-я]*)(?: |$)|температура тела|в тропиках|в голове|световой день`)
	informationOnly       = strings.Fields("74cc878659 eddd5baf3a 6d06b2dcf6 d785f31c84 09b75a44fd f5fcd754ec 16f97c3730 4bdc852877 b330458645 d407ff74d0 cd54d350af e942581bff 32ff6caf7b 91ec38c156 785cfe80e4 0263a1e105 cad76f25c3 01d9fe62cb")
	explicitQuestion      = strings.Fields("74cc878659 eddd5baf3a d785f31c84 09b75a44fd f5fcd754ec 16f97c3730 4bdc852877 b330458645 d407ff74d0 cd54d350af e942581bff 32ff6caf7b 0263a1e105")
	negatedOrQuotedAction = strings.Fields("7c795d6014 68c60b4052 03f52c5c0c")
)

type proposal struct {
	name  string
	apply func(*rule.RoutingPolicy, string, decision) decision
}

var candidates = []proposal{
	{"leading-filler", func(p *rule.RoutingPolicy, text string, before decision) decision {
		if before.Rule != "jarvis_default" {
			return before
		}
		clean := text
		for i := 0; i < 3; i++ {
			clean = preamble.ReplaceAllString(clean, "")
		}
		if clean != text {
			got := p.DecideStatic(clean)
			if got.Rule == "yandex_services" {
				return decision{got.Rule, got.Route}
			}
		}
		return before
	}},
	{"home-device-alias", func(_ *rule.RoutingPolicy, text string, before decision) decision {
		if before.Rule == "jarvis_default" && homeAlias.MatchString(key(text)) {
			return decision{"yandex_smart_home", "yandex"}
		}
		return before
	}},
	{"home-non-action", func(_ *rule.RoutingPolicy, text string, before decision) decision {
		if before.Rule != "yandex_smart_home" {
			return before
		}
		s := key(text)
		if outdoor.MatchString(s) {
			return decision{"yandex_services", "yandex"}
		}
		if nonHome.MatchString(s) || regexpReadOnlySpeech(s) {
			return decision{"jarvis_default", "llm"}
		}
		return before
	}},
}

func regexpReadOnlySpeech(s string) bool {
	for _, prefix := range []string{"прочитай ", "озвучь ", "произнеси ", "гость просит ", "гость спрашивает "} {
		if strings.HasPrefix(s, prefix) {
			return true
		}
	}
	return false
}

func annotations() (map[string]bool, error) {
	f, err := os.Open("gold-annotations.ndjson")
	if err != nil {
		return nil, err
	}
	defer f.Close()
	ids := map[string]bool{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var a struct {
			ID   string `json:"id"`
			Sure bool   `json:"sure"`
		}
		if json.Unmarshal(sc.Bytes(), &a) != nil || !labelRE.MatchString(a.ID) {
			return nil, errors.New("неверная независимая аннотация")
		}
		if _, ok := ids[a.ID]; ok {
			return nil, errors.New("повтор независимой аннотации")
		}
		ids[a.ID] = a.Sure
	}
	return ids, sc.Err()
}

func suitePaths(suite string) ([]string, error) {
	paths, err := filepath.Glob("corpus/" + suite + "/*.ndjson")
	if err != nil || len(paths) == 0 {
		return nil, errors.New("корпус для оценки предложений не найден")
	}
	return paths, nil
}

func simulateProposals(p *rule.RoutingPolicy, split string) (bool, error) {
	if split != "train" && split != "holdout" {
		return false, errors.New("допустимые срезы: train или holdout")
	}
	sure, err := annotations()
	if err != nil {
		return false, err
	}
	type counts struct {
		impact, fixedRoute, fixedClass, lostRoute, lostClass                              int
		snapshotChanges, snapshotExpected, snapshotSide, snapshotSideRoute, snapshotOther int
	}
	results := make([]counts, len(candidates))
	goldPaths, err := suitePaths("gold")
	if err != nil {
		return false, err
	}
	var rows []sample
	if _, err = readCorpus(goldPaths, true, func(s sample) { rows = append(rows, s) }); err != nil {
		return false, err
	}
	slices.SortFunc(rows, func(a, b sample) int {
		aHash, bHash := sha256.Sum256([]byte(a.ID)), sha256.Sum256([]byte(b.ID))
		if n := bytes.Compare(aHash[:], bHash[:]); n != 0 {
			return n
		}
		return strings.Compare(a.ID, b.ID)
	})
	half := len(rows) / 2
	semantic := make(map[string]decision, len(rows))
	var scored, falseHome, sureFalseHome, info, questions, negated int
	for j, s := range rows {
		certain, ok := sure[s.ID]
		if !ok {
			return false, errors.New("часть gold не имеет независимой аннотации уверенности")
		}
		want := s.Expect
		got := p.DecideStatic(s.Text)
		before := decision{got.Rule, got.Route}
		oldClass := ruleClass(before.Rule)
		if split == "holdout" && want.Route != "" && oldClass == "smart_home" && want.Rule != "smart_home" && s.ID != "606b8df008" {
			falseHome++
			if certain {
				sureFalseHome++
			}
			if slices.Contains(informationOnly, s.ID) {
				info++
			}
			if slices.Contains(explicitQuestion, s.ID) {
				questions++
			}
			if slices.Contains(negatedOrQuotedAction, s.ID) {
				negated++
			}
		}
		if want.Route == "" || ambiguousRepeat(s) {
			continue
		}
		if split == "holdout" {
			semantic[key(s.Text)] = want
		}
		if !certain || (j < half) != (split == "train") {
			continue
		}
		scored++
		for i, candidate := range candidates {
			after := candidate.apply(p, s.Text, before)
			if after == before {
				continue
			}
			c := &results[i]
			oldMatched := before.Route == want.Route && oldClass == want.Rule
			newMatched := after.Route == want.Route && ruleClass(after.Rule) == want.Rule
			if !oldMatched {
				c.impact++
			}
			if !oldMatched && newMatched {
				c.fixedClass++
			}
			if oldMatched && !newMatched {
				c.lostClass++
			}
			if before.Route != want.Route && after.Route == want.Route {
				c.fixedRoute++
			}
			if before.Route == want.Route && after.Route != want.Route {
				c.lostRoute++
			}
		}
	}
	fmt.Printf("split=%s train=%d holdout=%d sure_scored=%d api_calls=0\n", split, half, len(rows)-half, scored)
	if split == "train" {
		for i, candidate := range candidates {
			c := results[i]
			fmt.Printf("proposal=%s sure_mismatches_touched=%d sure_fixed_route=%d sure_fixed_class=%d sure_lost_route=%d sure_lost_class=%d\n", candidate.name, c.impact, c.fixedRoute, c.fixedClass, c.lostRoute, c.lostClass)
		}
		return true, nil
	}
	snapshotPaths, err := suitePaths("snapshot")
	if err != nil {
		return false, err
	}
	snapshotCount, err := readCorpus(snapshotPaths, false, func(s sample) {
		got := p.DecideStatic(s.Text)
		before := decision{got.Rule, got.Route}
		want, labeled := semantic[key(s.Text)]
		for i, candidate := range candidates {
			after := candidate.apply(p, s.Text, before)
			if after == before {
				continue
			}
			c := &results[i]
			c.snapshotChanges++
			oldMatched := before.Route == want.Route && ruleClass(before.Rule) == want.Rule
			newMatched := after.Route == want.Route && ruleClass(after.Rule) == want.Rule
			switch {
			case labeled && !oldMatched && newMatched:
				c.snapshotExpected++
			case labeled && (oldMatched && !newMatched || before.Route == want.Route && after.Route != want.Route):
				c.snapshotSide++
				if before.Route == want.Route && after.Route != want.Route {
					c.snapshotSideRoute++
				}
			default:
				c.snapshotOther++
			}
		}
	})
	if err != nil {
		return false, err
	}
	fmt.Printf("snapshot=%d false_smart_home=%d sure_false_smart_home=%d information_only=%d explicit_question=%d negated_or_quoted_action=%d\n", snapshotCount, falseHome, sureFalseHome, info, questions, negated)
	for i, candidate := range candidates {
		c := results[i]
		fmt.Printf("proposal=%s sure_mismatches_touched=%d sure_fixed_route=%d sure_fixed_class=%d sure_lost_route=%d sure_lost_class=%d snapshot_changes=%d snapshot_expected=%d snapshot_side=%d snapshot_side_route=%d snapshot_other=%d\n", candidate.name, c.impact, c.fixedRoute, c.fixedClass, c.lostRoute, c.lostClass, c.snapshotChanges, c.snapshotExpected, c.snapshotSide, c.snapshotSideRoute, c.snapshotOther)
	}
	return true, nil
}
