package preview

import (
	"encoding/json"
	"jarvis-router/internal/routing"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func TestLiveRoutingRevision742a1af7(t *testing.T) {
	b, e := os.ReadFile("current.json")
	if e != nil {
		t.Fatal(e)
	}
	var v struct {
		Rules []struct {
			Name, Route string
			Disabled    bool
			System      string `json:"system_prompt"`
			Match       struct {
				Regex string
				Any   []string `json:"contains_any"`
			}
		}
		Groups []struct {
			Name string
			Rows [][2]string
		}
	}
	if e = json.Unmarshal(b, &v); e != nil {
		t.Fatal(e)
	}
	if len(v.Rules) != 12 || v.Rules[2].Match.Regex != routing.Native || v.Rules[1].Match.Regex != routing.ThinkPrefix {
		t.Fatal("rule drift")
	}
	a, e := os.ReadFile("../spotify.regex")
	if e != nil || v.Rules[0].Match.Regex != string(a) {
		t.Fatal("spotify rule drift")
	}
	p := RoutingPolicy{defaultRoute: "llm"}
	for _, r := range v.Rules {
		if r.Disabled {
			t.Fatal("unexpected disabled rule")
		}
		h := compiledRule{name: r.Name, route: r.Route, systemPrompt: r.System, any: r.Match.Any}
		if r.Match.Regex != "" {
			h.regex = regexp.MustCompile("(?i)" + r.Match.Regex)
		}
		p.rules = append(p.rules, h)
	}
	covered := map[string]bool{}
	for _, g := range v.Groups {
		okCount := 0
		for idx, pair := range g.Rows {
			i, err := strconv.Atoi(pair[1])
			if err != nil {
				t.Fatal(err)
			}
			w := pair[0]
			hit, found := p.matchPromptRule(w)
			if !found {
				hit = p.Preview(w)
			}
			if i < 0 {
				if hit.Rule != "" {
					t.Errorf("%s %d expected none", g.Name, idx)
				}
				continue
			}
			r := v.Rules[i]
			if hit.Rule != r.Name || hit.Route != r.Route || (i == 0 && !strings.Contains(hit.SystemPrompt, "JARVIS_LOCAL_EXEC")) {
				t.Errorf("group %s index %d expected %s got %s", g.Name, idx, r.Name, hit.Rule)
				continue
			}
			covered[r.Name] = true
			okCount++
		}
		t.Logf("%s %d/%d", g.Name, okCount, len(g.Rows))
	}
	if len(covered) != 12 {
		t.Errorf("coverage %d/12", len(covered))
	}
}
