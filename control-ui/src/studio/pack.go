package studio

import (
	"encoding/json"
	j2 "encoding/json/v2"
	"fmt"
	"math"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"jarviscontrol/panel"
)

const (
	Format     = "jarvis-pack"
	Width      = 25
	Height     = 16
	PackLimit  = 48 << 10
	AddonLimit = 128 << 10
	maxPacks   = 12
	maxScenes  = 24
	maxLayers  = 16
)

type Problem string

func (p Problem) Error() string { return string(p) }

func wrong(path, format string, args ...any) error {
	return Problem(path + ": " + fmt.Sprintf(format, args...))
}

var (
	ident = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)
	hexed = regexp.MustCompile(`^#[0-9A-F]{6}$`)
)

var Groups = []string{"weather", "music", "jarvis", "face", "own"}
var Patterns = []string{"solid", "breathe", "comet", "dual_orbit", "rainbow_soft", "gradient_spin", "vu_arc", "stereo_balance", "countdown_ring", "pulse_alert", "off"}
var Widgets = []string{"date", "weekday", "seconds", "minute", "temp", "status", "timer", "track", "text"}

type Ring struct {
	Pattern    string `json:"pattern"`
	From       string `json:"from"`
	To         string `json:"to"`
	Speed      int    `json:"speed"`
	Tail       int    `json:"tail"`
	Brightness int    `json:"brightness"`
	NightMax   int    `json:"night_max"`
	Reverse    bool   `json:"reverse"`
}

func (r Ring) check(path string) error {
	switch {
	case !slices.Contains(Patterns, r.Pattern):
		return wrong(path+".pattern", "нет такого рисунка")
	case !hexed.MatchString(r.From):
		return wrong(path+".from", "нужен цвет вида #RRGGBB заглавными")
	case !hexed.MatchString(r.To):
		return wrong(path+".to", "нужен цвет вида #RRGGBB заглавными")
	}
	return within(path, []bound{{"speed", r.Speed, 1, 100}, {"tail", r.Tail, 1, 100}, {"brightness", r.Brightness, 0, 100}, {"night_max", r.NightMax, 0, 100}})
}

type bound struct {
	name      string
	v, lo, hi int
}

func within(path string, list []bound) error {
	for _, b := range list {
		if b.v < b.lo || b.v > b.hi {
			return wrong(path+"."+b.name, "от %d до %d", b.lo, b.hi)
		}
	}
	return nil
}

type Clock struct {
	Font  string `json:"font"`
	Hours int    `json:"hours"`
	Colon string `json:"colon"`
}

func (c Clock) check(path string) error {
	switch {
	case !slices.Contains([]string{"3x5", "4x6", "large", "compact"}, c.Font):
		return wrong(path+".font", "3x5, 4x6, large или compact")
	case c.Hours != 12 && c.Hours != 24:
		return wrong(path+".hours", "12 или 24")
	case !slices.Contains([]string{"blink", "breathe", "steady"}, c.Colon):
		return wrong(path+".colon", "blink, breathe или steady")
	}
	return nil
}

type Layer map[string]any

type Scene struct {
	ID         string  `json:"id"`
	Title      string  `json:"title"`
	Group      string  `json:"group"`
	Speed      int     `json:"speed"`
	Brightness int     `json:"brightness"`
	Layers     []Layer `json:"layers"`
	Ring       *Ring   `json:"ring,omitempty"`
}

type Face struct {
	ID      string   `json:"id"`
	Title   string   `json:"title"`
	Clock   Clock    `json:"clock"`
	Widgets []string `json:"widgets"`
	RotateS int      `json:"rotate_s"`
}

type RingPreset struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Ring  Ring   `json:"ring"`
}

type Pack struct {
	Format  string       `json:"format"`
	Version int          `json:"version"`
	ID      string       `json:"id"`
	Title   string       `json:"title"`
	Scenes  []Scene      `json:"scenes"`
	Faces   []Face       `json:"faces"`
	Rings   []RingPreset `json:"rings"`
}

type Addons struct {
	Version int    `json:"version"`
	Packs   []Pack `json:"packs"`
}

type span struct{ lo, hi float64 }

var numbers = map[string]span{
	"level": {0, 100}, "x": {-25, 50}, "y": {-16, 32}, "w": {1, 25}, "h": {1, 16}, "r": {0.5, 20}, "rx": {0, 14}, "ry": {0, 9},
	"vx": {-60, 60}, "vy": {-60, 60}, "sway_x": {0, 8}, "sway_y": {0, 8}, "sway_ms": {200, 60000}, "ms": {40, 60000},
	"count": {1, 60}, "length": {1, 6}, "seed": {0, 9999}, "scale": {1, 12}, "cut": {0, 95}, "from": {0, 100}, "to": {0, 100},
	"gap": {0, 3}, "amp": {0, 8}, "cycles": {0.25, 8}, "thick": {1, 4}, "tail": {0, 100}, "scroll": {0, 100},
	"period_ms": {80, 60000}, "min": {0, 100}, "phase": {0, 100}, "duty": {1, 99},
}
var whole = map[string]bool{"level": true, "w": true, "h": true, "count": true, "length": true, "seed": true, "gap": true, "sway_ms": true, "ms": true, "period_ms": true, "min": true, "phase": true, "duty": true}
var flags = map[string]bool{"wrap": true, "fade": true, "twinkle": true, "wind": true, "peaks": true, "fill": true}
var words = map[string][]string{
	"dir": {"up", "down", "left", "right"}, "anchor": {"top", "center", "bottom"}, "align": {"left", "center", "right"}, "source": {"sine", "audio"},
	"font": {"3x5", "4x6", "large"}, "wave": {"sine", "triangle", "blink", "beat", "level", "flash"},
}
var bindings = map[string][]string{
	"text":     {"time", "date", "weekday", "seconds", "temp", "wind", "track", "timer", "status", "volume"},
	"progress": {"track", "minute", "timer", "volume", "cycle"},
}

type shape struct{ need, may string }

const box = " x y w h"

var shapes = map[string]shape{
	"sprite":    {"rows", "x y vx vy sway_x sway_y sway_ms wrap wind"},
	"frames":    {"items ms", "x y fade"},
	"particles": {"count vx vy", "length sway_x sway_ms twinkle wind seed" + box},
	"noise":     {"scale", "vx vy cut wind seed" + box},
	"fill":      {"from to", "dir" + box},
	"bars":      {"count", "gap anchor peaks" + box},
	"wave":      {"y amp cycles", "source ms thick x w"},
	"ripple":    {"x y r ms", "count thick"},
	"circle":    {"x y r", "fill thick"},
	"orbit":     {"x y rx ry count ms", "tail"},
	"text":      {"", "text value font x y w align scroll"},
	"progress":  {"value x y w h", "ms"},
}

func check(path, name string, v any) error {
	if r, ok := numbers[name]; ok {
		n, ok := v.(float64)
		if !ok || math.IsNaN(n) || n < r.lo || n > r.hi {
			return wrong(path+"."+name, "число от %g до %g", r.lo, r.hi)
		}
		if whole[name] && n != math.Trunc(n) {
			return wrong(path+"."+name, "нужно целое число")
		}
		return nil
	}
	if flags[name] {
		if _, ok := v.(bool); !ok {
			return wrong(path+"."+name, "true или false")
		}
		return nil
	}
	if list, ok := words[name]; ok {
		if s, _ := v.(string); !slices.Contains(list, s) {
			return wrong(path+"."+name, "%s", strings.Join(list, ", "))
		}
	}
	return nil
}

func rows(path string, v any) error {
	list, ok := v.([]any)
	if !ok || len(list) < 1 || len(list) > Height {
		return wrong(path, "от 1 до %d строк", Height)
	}
	width := -1
	for i, x := range list {
		s, ok := x.(string)
		if !ok || len(s) < 1 || len(s) > Width || width >= 0 && len(s) != width || strings.Trim(s, ".0123456789#") != "" {
			return wrong(fmt.Sprintf("%s[%d]", path, i), "строка до %d знаков из набора . 0–9 #, все одной длины", Width)
		}
		width = len(s)
	}
	return nil
}

func (l Layer) check(path string) error {
	kind, _ := l["type"].(string)
	form, ok := shapes[kind]
	if !ok {
		return wrong(path+".type", "нет такого слоя")
	}
	need, may := strings.Fields(form.need), strings.Fields(form.may)
	for _, name := range need {
		if _, ok := l[name]; !ok {
			return wrong(path+"."+name, "обязательное поле слоя %s", kind)
		}
	}
	names := make([]string, 0, len(l))
	for name := range l {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		v := l[name]
		switch {
		case name == "type":
			continue
		case name == "mod":
			if err := modulation(path+".mod", v); err != nil {
				return err
			}
			continue
		case name != "level" && !slices.Contains(need, name) && !slices.Contains(may, name):
			return wrong(path+"."+name, "лишнее поле слоя %s", kind)
		case name == "rows":
			if err := rows(path+".rows", v); err != nil {
				return err
			}
			continue
		case name == "items":
			list, ok := v.([]any)
			if !ok || len(list) < 2 || len(list) > 8 {
				return wrong(path+".items", "от 2 до 8 кадров")
			}
			for i, one := range list {
				if err := rows(fmt.Sprintf("%s.items[%d]", path, i), one); err != nil {
					return err
				}
			}
			continue
		case name == "text":
			s, ok := v.(string)
			if !ok || !Line(s, 80) || s == "" {
				return wrong(path+".text", "от 1 до 80 печатных знаков")
			}
			continue
		case name == "value":
			if s, _ := v.(string); !slices.Contains(bindings[kind], s) {
				return wrong(path+".value", "%s", strings.Join(bindings[kind], ", "))
			}
			continue
		}
		if err := check(path, name, v); err != nil {
			return err
		}
	}
	if kind == "text" {
		_, a := l["text"]
		_, b := l["value"]
		if a == b {
			return wrong(path, "нужно ровно одно из полей text и value")
		}
	}
	if kind == "bars" && l["count"].(float64) > Width {
		return wrong(path+".count", "для столбиков от 1 до %d", Width)
	}
	if (kind == "ripple" || kind == "orbit") && l["count"] != nil && l["count"].(float64) > 8 {
		return wrong(path+".count", "от 1 до 8")
	}
	return nil
}

func modulation(path string, v any) error {
	m, ok := v.(map[string]any)
	if !ok || m["wave"] == nil {
		return wrong(path, "объект с полем wave")
	}
	names := make([]string, 0, len(m))
	for name := range m {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if !slices.Contains([]string{"wave", "period_ms", "min", "phase", "duty"}, name) {
			return wrong(path+"."+name, "лишнее поле")
		}
		if err := check(path, name, m[name]); err != nil {
			return err
		}
	}
	return nil
}

func Line(s string, limit int) bool {
	return utf8.ValidString(s) && utf8.RuneCountInString(s) <= limit && panel.Printable(s)
}

func title(path, s string) error {
	n := utf8.RuneCountInString(s)
	if !utf8.ValidString(s) || n < 1 || n > 40 || strings.TrimSpace(s) != s || strings.ContainsFunc(s, func(r rune) bool { return !unicode.IsPrint(r) }) {
		return wrong(path, "от 1 до 40 знаков без пробелов по краям")
	}
	return nil
}

func unique(path string, seen map[string]bool, id string) error {
	if !ident.MatchString(id) {
		return wrong(path+".id", "латиница в нижнем регистре, цифры и дефис, до 32 знаков")
	}
	if seen[id] {
		return wrong(path+".id", "повторяется: %s", id)
	}
	seen[id] = true
	return nil
}

func (f Face) check(path string) error {
	if err := f.Clock.check(path + ".clock"); err != nil {
		return err
	}
	return widgets(path, f.Widgets, f.RotateS)
}

func widgets(path string, list []string, rotate int) error {
	seen := map[string]bool{}
	for i, w := range list {
		if !slices.Contains(Widgets, w) || seen[w] {
			return wrong(fmt.Sprintf("%s.widgets[%d]", path, i), "неизвестный или повторный виджет")
		}
		seen[w] = true
	}
	return within(path, []bound{{"rotate_s", rotate, 2, 60}})
}

func (p *Pack) check(path string) error {
	switch {
	case p.Format != Format:
		return wrong(path+".format", "нужно %s", Format)
	case p.Version != 1:
		return wrong(path+".version", "поддерживается версия 1")
	case !ident.MatchString(p.ID):
		return wrong(path+".id", "латиница в нижнем регистре, цифры и дефис, до 32 знаков")
	case len(p.Scenes)+len(p.Faces)+len(p.Rings) == 0:
		return wrong(path, "пакет пуст")
	case len(p.Scenes) > maxScenes || len(p.Faces) > maxScenes || len(p.Rings) > maxScenes:
		return wrong(path, "не больше %d сцен, циферблатов и колец", maxScenes)
	}
	if err := title(path+".title", p.Title); err != nil {
		return err
	}
	if p.Scenes == nil {
		p.Scenes = []Scene{}
	}
	if p.Faces == nil {
		p.Faces = []Face{}
	}
	if p.Rings == nil {
		p.Rings = []RingPreset{}
	}
	seen := map[string]bool{}
	for i, s := range p.Scenes {
		at := fmt.Sprintf("%s.scenes[%d]", path, i)
		if err := unique(at, seen, s.ID); err != nil {
			return err
		}
		if err := title(at+".title", s.Title); err != nil {
			return err
		}
		if !slices.Contains(Groups, s.Group) {
			return wrong(at+".group", "%s", strings.Join(Groups, ", "))
		}
		if err := within(at, []bound{{"speed", s.Speed, 1, 100}, {"brightness", s.Brightness, 0, 100}}); err != nil {
			return err
		}
		if len(s.Layers) < 1 || len(s.Layers) > maxLayers {
			return wrong(at+".layers", "от 1 до %d слоёв", maxLayers)
		}
		for j, l := range s.Layers {
			if err := l.check(fmt.Sprintf("%s.layers[%d]", at, j)); err != nil {
				return err
			}
		}
		if s.Ring != nil {
			if err := s.Ring.check(at + ".ring"); err != nil {
				return err
			}
		}
	}
	seen = map[string]bool{}
	for i := range p.Faces {
		f := &p.Faces[i]
		at := fmt.Sprintf("%s.faces[%d]", path, i)
		if err := unique(at, seen, f.ID); err != nil {
			return err
		}
		if err := title(at+".title", f.Title); err != nil {
			return err
		}
		if f.Widgets == nil {
			f.Widgets = []string{}
		}
		if err := f.check(at); err != nil {
			return err
		}
	}
	seen = map[string]bool{}
	for i, r := range p.Rings {
		at := fmt.Sprintf("%s.rings[%d]", path, i)
		if err := unique(at, seen, r.ID); err != nil {
			return err
		}
		if err := title(at+".title", r.Title); err != nil {
			return err
		}
		if err := r.Ring.check(at + ".ring"); err != nil {
			return err
		}
	}
	return nil
}

func decode(raw []byte, v any, limit int) error {
	if len(raw) == 0 || len(raw) > limit {
		return Problem(fmt.Sprintf("Размер JSON: до %d КиБ", limit>>10))
	}
	if err := j2.Unmarshal(raw, v, j2.RejectUnknownMembers(true)); err != nil {
		var bad *j2.SemanticError
		if as(err, &bad) && bad.JSONPointer != "" {
			return wrong(clip(string(bad.JSONPointer)), "лишнее поле или неверный тип")
		}
		return Problem("Это не JSON нужного формата")
	}
	return nil
}

func clip(s string) string {
	if len(s) > 120 || !utf8.ValidString(s) || strings.ContainsFunc(s, func(r rune) bool { return !unicode.IsPrint(r) }) {
		return "поле"
	}
	return s
}

func ParsePack(raw []byte) (Pack, error) {
	var p Pack
	if err := decode(raw, &p, PackLimit); err != nil {
		return Pack{}, err
	}
	if err := p.check("pack"); err != nil {
		return Pack{}, err
	}
	return p, nil
}

func ParseAddons(raw []byte, reserved []string) (Addons, error) {
	var a Addons
	if err := decode(raw, &a, AddonLimit); err != nil {
		return Addons{}, err
	}
	if a.Version != 1 {
		return Addons{}, wrong("version", "поддерживается версия 1")
	}
	if len(a.Packs) > maxPacks {
		return Addons{}, wrong("packs", "не больше %d дополнений", maxPacks)
	}
	if a.Packs == nil {
		a.Packs = []Pack{}
	}
	seen := map[string]bool{}
	for _, id := range reserved {
		seen[id] = true
	}
	for i := range a.Packs {
		at := fmt.Sprintf("packs[%d]", i)
		if err := a.Packs[i].check(at); err != nil {
			return Addons{}, err
		}
		if seen[a.Packs[i].ID] {
			return Addons{}, wrong(at+".id", "имя занято: %s", a.Packs[i].ID)
		}
		seen[a.Packs[i].ID] = true
	}
	return a, nil
}

func Marshal(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}
