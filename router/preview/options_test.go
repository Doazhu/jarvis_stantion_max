package preview

import (
	"encoding/json"
	"jarvis-router/internal/options"
	"os"
	"regexp"
	"testing"
)

func TestReservedMacroRoutes(t *testing.T) {
	b, e := os.ReadFile("current.json")
	if e != nil {
		t.Fatal(e)
	}
	var snap struct {
		Rules []struct {
			Name, Route string
			Match       struct {
				Regex string
				Any   []string `json:"contains_any"`
			}
		}
		Groups []struct{ Rows [][2]string }
	}
	if e = json.Unmarshal(b, &snap); e != nil {
		t.Fatal(e)
	}
	p := RoutingPolicy{defaultRoute: "llm"}
	for _, v := range snap.Rules {
		r := compiledRule{name: v.Name, route: v.Route, any: v.Match.Any}
		if v.Match.Regex != "" {
			r.regex = regexp.MustCompile("(?i)" + v.Match.Regex)
		}
		p.rules = append(p.rules, r)
	}
	data, e := os.ReadFile("../internal/options/testdata/v1.json")
	if e != nil {
		t.Fatal(e)
	}
	c, e := options.Parse(data, options.All)
	if e != nil {
		t.Fatal(e)
	}
	c.Macros.Enabled = true
	c.Greeting.Enabled = true
	for _, s := range []string{"ты на связи", "дай знак", "слышно меня"} {
		c.Macros.Items = append(c.Macros.Items, options.Item{Enabled: true, Phrase: s, Reply: "Я здесь."})
	}
	if e = c.Validate(options.All); e != nil {
		t.Fatal(e)
	}
	count := 0
	for _, group := range snap.Groups {
		for _, pair := range group.Rows {
			count++
			if _, hit := c.Local(pair[0]); hit {
				t.Errorf("collision at %d", count)
			}
		}
	}
	if count != 822 {
		t.Fatal("unexpected baseline")
	}
	for _, q := range []string{"проверка связи", "ты на связи", "дай знак", "слышно меня", "поприветствуй гостей"} {
		for _, probe := range []string{q, "Джарвис, " + q + "!"} {
			r := p.Preview(probe)
			if h, ok := p.matchPromptRule(probe); ok {
				r = h
			}
			_, ok := c.Local(probe)
			if r.Rule != "jarvis_default" || r.Route != "llm" || !ok {
				t.Errorf("proposed phrase %q matched %s", probe, r.Rule)
			}
		}
	}
	t.Logf("protected_cases=%d collisions=0 preexisting_default=10/10", count)
}
