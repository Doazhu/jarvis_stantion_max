package studio

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
)

func builtin(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("../web/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func packs(t *testing.T) map[string]Pack {
	all := map[string]Pack{}
	for _, id := range []string{"weather", "music", "jarvis", "faces"} {
		p, err := ParsePack(builtin(t, "pack-"+id+".json"))
		if err != nil {
			t.Fatal(id, err)
		}
		if p.ID != id {
			t.Fatal("имя файла и пакета расходятся", id, p.ID)
		}
		all[id] = p
	}
	return all
}

func TestBuiltinPacks(t *testing.T) {
	all := packs(t)
	have := func(id string) []string {
		var ids []string
		for _, s := range all[id].Scenes {
			ids = append(ids, s.ID)
			if s.Group != id {
				t.Fatal("чужая группа", id, s.ID)
			}
		}
		return ids
	}
	for id, want := range map[string]string{
		"weather": "clear partly cloudy rain downpour snow storm fog wind frost heat",
		"music":   "bars scope spread pulse track pause skip",
		"jarvis":  "idle listening thinking speaking timer notify fallback guest night mute",
	} {
		if got := have(id); !slices.Equal(got, strings.Fields(want)) {
			t.Fatal(id, got)
		}
	}
	used := map[string]bool{}
	for _, r := range all["faces"].Rings {
		used[r.Ring.Pattern] = true
	}
	for _, p := range Patterns {
		if !used[p] {
			t.Fatal("рисунок кольца не показан ни в одной заготовке", p)
		}
	}
}

func TestDefaultConfig(t *testing.T) {
	c, err := Parse(builtin(t, "studio.json"))
	if err != nil {
		t.Fatal(err)
	}
	all := packs(t)
	known := func(ref string) bool {
		pack, id, ok := strings.Cut(ref, "/")
		return !ok || slices.ContainsFunc(all[pack].Scenes, func(s Scene) bool { return s.ID == id })
	}
	for name, s := range c.States {
		if !known(s.Scene) {
			t.Fatal("сцена состояния не существует", name, s.Scene)
		}
	}
	if !known(c.Music.Scene) {
		t.Fatal(c.Music.Scene)
	}
}

func scenePack(layer string) []byte {
	return fmt.Appendf(nil, `{"format":"jarvis-pack","version":1,"id":"my","title":"Мой","scenes":[{"id":"one","title":"Одна","group":"own","speed":50,"brightness":80,"layers":[%s]}]}`, layer)
}

func TestLayers(t *testing.T) {
	for _, good := range []string{
		`{"type":"sprite","rows":["#.5","0.#"],"vx":1.5}`,
		`{"type":"frames","items":[["#"],["."]],"ms":200,"fade":true}`,
		`{"type":"text","text":"Привет"}`,
		`{"type":"text","value":"temp","w":11}`,
		`{"type":"fill","from":0,"to":100,"mod":{"wave":"blink","period_ms":900}}`,
	} {
		if _, err := ParsePack(scenePack(good)); err != nil {
			t.Error(good, err)
		}
	}
	for bad, at := range map[string]string{
		`{"type":"script","code":"alert(1)"}`:                              "layers[0].type",
		`{"type":"sprite"}`:                                                "layers[0].rows",
		`{"type":"sprite","rows":["#.","#"]}`:                              "rows[1]",
		`{"type":"sprite","rows":["<b>"]}`:                                 "rows[0]",
		`{"type":"sprite","rows":["#"],"onclick":"x"}`:                     "onclick",
		`{"type":"sprite","rows":["#"],"level":101}`:                       "level",
		`{"type":"sprite","rows":["#"],"level":1.5}`:                       "level",
		`{"type":"sprite","rows":["#"],"level":"80"}`:                      "level",
		`{"type":"sprite","rows":["#"],"mod":{"wave":"eval"}}`:             "mod.wave",
		`{"type":"sprite","rows":["#"],"mod":{"wave":"sine","js":"x"}}`:    "mod.js",
		`{"type":"particles","count":61,"vx":0,"vy":1}`:                    "count",
		`{"type":"bars","count":26}`:                                       "count",
		`{"type":"orbit","x":1,"y":1,"rx":1,"ry":1,"count":9,"ms":900}`:    "count",
		`{"type":"text","text":"a","value":"temp"}`:                        "layers[0]",
		`{"type":"text"}`:                                                  "layers[0]",
		`{"type":"text","text":"\u0001"}`:                                  "text",
		`{"type":"progress","value":"temp","x":0,"y":0,"w":9,"h":1}`:       "value",
		`{"type":"frames","items":[["#"]],"ms":200}`:                       "items",
		`{"type":"noise","scale":0}`:                                       "scale",
		`{"type":"wave","y":8,"amp":2,"cycles":1,"source":"https://evil"}`: "source",
	} {
		_, err := ParsePack(scenePack(bad))
		if err == nil || !strings.Contains(err.Error(), at) {
			t.Errorf("%s: %v", bad, err)
		}
	}
}

func TestPackLimits(t *testing.T) {
	base := string(scenePack(`{"type":"circle","x":1,"y":1,"r":2}`))
	for name, s := range map[string]string{
		"duplicate":  strings.Replace(base, `"version":1`, `"version":1,"version":1`, 1),
		"unknown":    strings.Replace(base, `"version":1`, `"version":1,"url":"x"`, 1),
		"case":       strings.Replace(base, `"title":"Мой"`, `"Title":"Мой"`, 1),
		"version":    strings.Replace(base, `"version":1`, `"version":2`, 1),
		"id":         strings.Replace(base, `"id":"my"`, `"id":"../my"`, 1),
		"title":      strings.Replace(base, `"title":"Мой"`, `"title":""`, 1),
		"group":      strings.Replace(base, `"group":"own"`, `"group":"x"`, 1),
		"speed":      strings.Replace(base, `"speed":50`, `"speed":0`, 1),
		"brightness": strings.Replace(base, `"brightness":80`, `"brightness":101`, 1),
		"tail":       base + "{}",
		"empty":      `{"format":"jarvis-pack","version":1,"id":"my","title":"Мой"}`,
		"huge":       base + strings.Repeat(" ", PackLimit),
		"null":       "null",
		"many":       string(scenePack(strings.TrimSuffix(strings.Repeat(`{"type":"circle","x":1,"y":1,"r":2},`, 17), ","))),
	} {
		if _, err := ParsePack([]byte(s)); err == nil {
			t.Error(name)
		}
	}
}

func TestAddons(t *testing.T) {
	one := string(scenePack(`{"type":"circle","x":1,"y":1,"r":2}`))
	wrap := func(list ...string) []byte {
		return []byte(`{"version":1,"packs":[` + strings.Join(list, ",") + `]}`)
	}
	a, err := ParseAddons(wrap(one), []string{"weather"})
	if err != nil || len(a.Packs) != 1 || a.Packs[0].Faces == nil {
		t.Fatal(err)
	}
	again, err := ParseAddons(Marshal(a), nil)
	if err != nil || string(Marshal(again)) != string(Marshal(a)) {
		t.Fatal("каноническая форма неустойчива", err)
	}
	if _, err = ParseAddons(wrap(one, one), nil); err == nil {
		t.Fatal("дубль")
	}
	if _, err = ParseAddons(wrap(one), []string{"my"}); err == nil {
		t.Fatal("занятое имя")
	}
	var many []string
	for i := range 13 {
		many = append(many, strings.Replace(one, `"id":"my"`, fmt.Sprintf(`"id":"my%d"`, i), 1))
	}
	if _, err = ParseAddons(wrap(many...), nil); err == nil {
		t.Fatal("больше двенадцати")
	}
}

func TestConfigRanges(t *testing.T) {
	raw := builtin(t, "studio.json")
	edit := func(f func(*Config)) error {
		var c Config
		if err := json.Unmarshal(raw, &c); err != nil {
			t.Fatal(err)
		}
		f(&c)
		_, err := Parse(Marshal(c))
		return err
	}
	frame := func(v byte) string {
		return base64.StdEncoding.EncodeToString([]byte(strings.Repeat(string([]byte{v}), Width*Height)))
	}
	for v := range 101 {
		if err := edit(func(c *Config) {
			c.Screen.Brightness, c.Screen.NightMax = v, 100-v
			s := c.States["idle"]
			s.Ring.Brightness, s.Ring.NightMax = v, v
			c.States["idle"] = s
			c.Frames.Items = []string{frame(byte(v))}
		}); err != nil {
			t.Fatal("шаг 1%", v, err)
		}
	}
	for name, f := range map[string]func(*Config){
		"brightness": func(c *Config) { c.Screen.Brightness = 101 },
		"night":      func(c *Config) { c.Screen.NightMax = -1 },
		"speed":      func(c *Config) { c.Text.Speed = 0 },
		"font":       func(c *Config) { c.Clock.Font = "9x9" },
		"hours":      func(c *Config) { c.Clock.Hours = 13 },
		"colon":      func(c *Config) { c.Clock.Colon = "x" },
		"widget":     func(c *Config) { c.Widgets = []string{"date", "date"} },
		"schedule":   func(c *Config) { c.Screen.Schedule.End = c.Screen.Schedule.Start },
		"hour":       func(c *Config) { c.Screen.Schedule.End = "24:00" },
		"state":      func(c *Config) { delete(c.States, "mute") },
		"foreign":    func(c *Config) { c.States["x"] = c.States["mute"]; delete(c.States, "mute") },
		"scene":      func(c *Config) { s := c.States["idle"]; s.Scene = "https://x"; c.States["idle"] = s },
		"colour":     func(c *Config) { c.Music.Ring.From = "red" },
		"text":       func(c *Config) { c.Text.Value = "\u202e" },
		"frame size": func(c *Config) { c.Frames.Items = []string{"AAAA"} },
		"frame max":  func(c *Config) { c.Frames.Items = []string{frame(101)} },
		"frames": func(c *Config) {
			for range 9 {
				c.Frames.Items = append(c.Frames.Items, frame(1))
			}
		},
		"tune": func(c *Config) { c.Tunes = map[string]Tune{"weather/rain": {101, 50}} },
	} {
		if edit(f) == nil {
			t.Error(name)
		}
	}
	if _, err := Parse([]byte(strings.Replace(string(raw), `"version": 1`, `"version": 1, "x": 1`, 1))); err == nil {
		t.Error("лишнее поле")
	}
}

func FuzzPack(f *testing.F) {
	for _, id := range []string{"weather", "music", "jarvis", "faces"} {
		b, _ := os.ReadFile("../web/pack-" + id + ".json")
		f.Add(b)
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		p, err := ParsePack(b)
		if err != nil {
			return
		}
		if _, err = ParsePack(Marshal(p)); err != nil && len(Marshal(p)) <= PackLimit {
			t.Fatal(err)
		}
	})
}

func TestExamplePack(t *testing.T) {
	p, err := ParsePack(builtin(t, "../../../docs/contracts/addon-example.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Scenes) != 1 || len(p.Faces) != 1 || len(p.Rings) != 1 {
		t.Fatal("пример неполный")
	}
}
