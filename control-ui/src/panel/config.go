package panel

import (
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	Width        = 25
	Height       = 16
	Segments     = 24
	MaxFrames    = 4
	MaxPalette   = 16
	MaxFPS       = 10
	MaxText      = 80
	NightCeiling = 35
	Preview      = "preview"
	Native       = "sdk_native"
	Disabled     = "hardware_disabled"
)

var (
	Modes    = []string{Preview, Native, Disabled}
	Scenes   = []string{"clock", "weather", "jarvis_state", "audio_level", "ticker", "custom_bitmap", "off"}
	Patterns = []string{"solid", "breathe", "comet", "vu_arc", "split_stereo", "pulse_alert", "off"}
	Names    = []string{"idle", "listening", "thinking", "speaking", "fallback", "mute", "error", "night", "guest"}
	Fields   = []string{"model", "tts", "spotify"}
	Fonts    = []string{"3x5", "4x6"}
	Styles   = []string{"bars", "wave"}
)

type ByState[T any] struct {
	Idle      T `json:"idle"`
	Listening T `json:"listening"`
	Thinking  T `json:"thinking"`
	Speaking  T `json:"speaking"`
	Fallback  T `json:"fallback"`
	Mute      T `json:"mute"`
	Error     T `json:"error"`
	Night     T `json:"night"`
	Guest     T `json:"guest"`
}

func (s ByState[T]) Get(name string) T {
	return map[string]T{"idle": s.Idle, "listening": s.Listening, "thinking": s.Thinking, "speaking": s.Speaking, "fallback": s.Fallback, "mute": s.Mute, "error": s.Error, "night": s.Night, "guest": s.Guest}[name]
}

type Brightness struct {
	Day   int `json:"day_pct"`
	Night int `json:"night_max_pct"`
}
type Schedule struct {
	Enabled bool   `json:"enabled"`
	Start   string `json:"start"`
	End     string `json:"end"`
	Off     bool   `json:"off_at_night"`
}
type Clock struct {
	Font  string `json:"font"`
	Color string `json:"color"`
	Blink bool   `json:"blink"`
	Date  bool   `json:"show_date"`
}
type Weather struct {
	Color string `json:"color"`
}
type Level struct {
	Style string `json:"style"`
	Bars  int    `json:"bars"`
	Low   string `json:"low_color"`
	High  string `json:"high_color"`
}
type Ticker struct {
	Fields []string `json:"fields"`
	Text   string   `json:"text"`
	Color  string   `json:"color"`
	Speed  int      `json:"speed_px_s"`
}
type Bitmap struct {
	FPS     int        `json:"fps"`
	Palette []string   `json:"palette"`
	Frames  [][]string `json:"frames"`
}
type Display struct {
	Enabled    bool            `json:"enabled"`
	Mode       string          `json:"output_mode"`
	Auto       bool            `json:"auto_scene"`
	Scene      string          `json:"scene"`
	States     ByState[string] `json:"states"`
	Brightness Brightness      `json:"brightness"`
	Schedule   Schedule        `json:"schedule"`
	Clock      Clock           `json:"clock"`
	Weather    Weather         `json:"weather"`
	Level      Level           `json:"audio_level"`
	Ticker     Ticker          `json:"ticker"`
	Bitmap     Bitmap          `json:"custom_bitmap"`
}
type Effect struct {
	Pattern    string `json:"pattern"`
	Color      string `json:"color"`
	Speed      int    `json:"speed"`
	Brightness int    `json:"brightness_pct"`
}
type Ring struct {
	Enabled    bool            `json:"enabled"`
	Brightness Brightness      `json:"brightness"`
	Off        bool            `json:"off_at_night"`
	States     ByState[Effect] `json:"states"`
}
type Config struct {
	Display Display `json:"display"`
	Ring    Ring    `json:"ring"`
}

func Default(clock, ring string, day, night int, start, end string) Config {
	day, night = max(0, min(100, day)), max(0, min(NightCeiling, night))
	return Config{
		Display: Display{
			Enabled: true, Mode: Preview, Auto: true, Scene: "clock",
			States:     ByState[string]{"clock", "jarvis_state", "jarvis_state", "audio_level", "jarvis_state", "jarvis_state", "jarvis_state", "clock", "jarvis_state"},
			Brightness: Brightness{day, night},
			Schedule:   Schedule{true, start, end, false},
			Clock:      Clock{"4x6", clock, true, false},
			Weather:    Weather{"#FFC857"},
			Level:      Level{"bars", 10, "#3DDC97", "#FF5C5C"},
			Ticker:     Ticker{[]string{"model", "tts", "spotify"}, "", ring, 8},
			Bitmap:     Bitmap{4, []string{"#000000", "#FFFFFF"}, [][]string{}},
		},
		Ring: Ring{
			Enabled: true, Brightness: Brightness{day, night},
			States: ByState[Effect]{
				Idle:      Effect{"breathe", ring, 1, 40},
				Listening: Effect{"comet", "#4DA3FF", 5, 100},
				Thinking:  Effect{"comet", "#B388FF", 3, 90},
				Speaking:  Effect{"vu_arc", ring, 5, 100},
				Fallback:  Effect{"breathe", "#FFC857", 4, 80},
				Mute:      Effect{"solid", "#FF5C5C", 1, 40},
				Error:     Effect{"pulse_alert", "#FF3B30", 6, 100},
				Night:     Effect{"off", "#1B2A49", 1, 20},
				Guest:     Effect{"solid", "#FF9F6E", 1, 50},
			},
		},
	}
}

var colorRx = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)
var timeRx = regexp.MustCompile(`^(?:[01][0-9]|2[0-3]):[0-5][0-9]$`)

type check struct{ err error }

func (c *check) that(ok bool, path, want string) {
	if !ok && c.err == nil {
		c.err = fmt.Errorf("%s: %s", path, want)
	}
}
func (c *check) color(v, path string) {
	c.that(colorRx.MatchString(v), path, "нужен цвет #RRGGBB")
}
func (c *check) span(v, lo, hi int, path string) {
	c.that(v >= lo && v <= hi, path, fmt.Sprintf("допустимо от %d до %d", lo, hi))
}
func (c *check) enum(v string, set []string, path string) {
	c.that(has(set, v), path, "допустимо "+strings.Join(set, ", "))
}
func (c *check) light(b Brightness, path string) {
	c.span(b.Day, 0, 100, path+".day_pct")
	c.span(b.Night, 0, NightCeiling, path+".night_max_pct")
}
func has(set []string, v string) bool {
	for _, x := range set {
		if x == v {
			return true
		}
	}
	return false
}

func (c Config) Validate() error {
	var k check
	d := c.Display
	k.enum(d.Mode, Modes, "display.output_mode")
	k.enum(d.Scene, Scenes, "display.scene")
	custom := !d.Auto && d.Scene == "custom_bitmap"
	for _, s := range Names {
		k.enum(d.States.Get(s), Scenes, "display.states."+s)
		custom = custom || d.Auto && d.States.Get(s) == "custom_bitmap"
	}
	k.light(d.Brightness, "display.brightness")
	k.that(timeRx.MatchString(d.Schedule.Start), "display.schedule.start", "нужно время ЧЧ:ММ")
	k.that(timeRx.MatchString(d.Schedule.End), "display.schedule.end", "нужно время ЧЧ:ММ")
	k.that(d.Schedule.Start != d.Schedule.End, "display.schedule", "начало и конец совпадают")
	k.enum(d.Clock.Font, Fonts, "display.clock.font")
	k.color(d.Clock.Color, "display.clock.color")
	k.color(d.Weather.Color, "display.weather.color")
	k.enum(d.Level.Style, Styles, "display.audio_level.style")
	k.span(d.Level.Bars, 8, 12, "display.audio_level.bars")
	k.color(d.Level.Low, "display.audio_level.low_color")
	k.color(d.Level.High, "display.audio_level.high_color")
	d.Ticker.validate(&k)
	d.Bitmap.validate(&k, custom)
	k.light(c.Ring.Brightness, "ring.brightness")
	for _, s := range Names {
		e, p := c.Ring.States.Get(s), "ring.states."+s
		k.enum(e.Pattern, Patterns, p+".pattern")
		k.color(e.Color, p+".color")
		k.span(e.Speed, 1, 10, p+".speed")
		k.span(e.Brightness, 0, 100, p+".brightness_pct")
	}
	return k.err
}
func (t Ticker) validate(k *check) {
	k.that(t.Fields != nil && len(t.Fields) <= len(Fields), "display.ticker.fields", "нужен список до трёх полей")
	seen := map[string]bool{}
	for _, f := range t.Fields {
		k.enum(f, Fields, "display.ticker.fields")
		k.that(!seen[f], "display.ticker.fields", "поле повторяется")
		seen[f] = true
	}
	k.color(t.Color, "display.ticker.color")
	k.span(t.Speed, 2, 20, "display.ticker.speed_px_s")
	k.that(utf8.ValidString(t.Text) && utf8.RuneCountInString(t.Text) <= MaxText, "display.ticker.text", fmt.Sprintf("до %d знаков", MaxText))
	k.that(printable(t.Text), "display.ticker.text", "допустимы буквы, цифры, пробел и знаки .,:!?+-%°·")
}
func (b Bitmap) validate(k *check, used bool) {
	const p = "display.custom_bitmap"
	k.span(b.FPS, 1, MaxFPS, p+".fps")
	k.span(len(b.Palette), 1, MaxPalette, p+".palette")
	for i, c := range b.Palette {
		k.color(c, fmt.Sprintf("%s.palette[%d]", p, i))
	}
	k.that(b.Frames != nil && len(b.Frames) <= MaxFrames, p+".frames", fmt.Sprintf("нужно от 0 до %d кадров", MaxFrames))
	k.that(!used || len(b.Frames) > 0, p+".frames", "сцена выбрана, но кадров нет")
	for i, f := range b.Frames {
		if k.err != nil {
			return
		}
		k.that(len(f) == Height, fmt.Sprintf("%s.frames[%d]", p, i), fmt.Sprintf("нужно ровно %d строк", Height))
		for y, row := range f {
			at := fmt.Sprintf("%s.frames[%d][%d]", p, i, y)
			k.that(len(row) == Width, at, fmt.Sprintf("нужно ровно %d знаков", Width))
			for j := range len(row) {
				n := index(row[j])
				k.that(n >= 0 && n < len(b.Palette), at, "нет такого номера в палитре")
			}
			if k.err != nil {
				return
			}
		}
	}
}
func index(c byte) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10
	}
	return -1
}

func (s Schedule) Active(t time.Time) bool {
	if !s.Enabled || s.Start == s.End {
		return false
	}
	now := t.In(zone).Format("15:04")
	if s.Start < s.End {
		return now >= s.Start && now < s.End
	}
	return now >= s.Start || now < s.End
}

var zone = time.FixedZone("MSK", 3*3600)
