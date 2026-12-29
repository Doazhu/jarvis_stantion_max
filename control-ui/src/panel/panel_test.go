package panel

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

var noon = time.Date(2026, 12, 29, 12, 34, 0, 0, zone)

func base() Config { return Default("#ECF3FF", "#58C9BB", 60, 12, "23:00", "07:00") }
func peak(b []byte) (m byte) {
	for _, v := range b {
		m = max(m, v)
	}
	return
}
func rows(c string, h int) []string {
	r := make([]string, h)
	for i := range r {
		r[i] = c
	}
	return r
}
func dump(f Frame) string {
	var b strings.Builder
	for y := range Height {
		for x := range Width {
			i := (y*Width + x) * 3
			b.WriteByte(" .:*#"[min(4, int(peak(f.Screen[i:i+3]))/40)])
		}
		b.WriteByte('\n')
	}
	for i := range Segments {
		b.WriteByte(" .:*#"[min(4, int(peak(f.Ring[i*3:i*3+3]))/40)])
	}
	return b.String()
}

func TestSprites(t *testing.T) {
	same := func(name string, s sprite, h int) {
		if h > 0 && len(s) != h {
			t.Fatalf("%s rows=%d", name, len(s))
		}
		for _, r := range s {
			if len(r) != len(s[0]) || strings.Trim(r, ".#") != "" {
				t.Fatalf("%s row %q", name, r)
			}
		}
	}
	for r, g := range glyphs {
		same(string(r), g, 5)
	}
	for i, g := range digits {
		same(fmt.Sprint(i), g, 6)
	}
	for k, g := range icons {
		same(k, g, 0)
	}
	for k, v := range conditions {
		if icons[v] == nil {
			t.Fatal(k)
		}
	}
	for r := 'А'; r <= 'Я'; r++ {
		if glyphs[r] == nil {
			t.Fatalf("no glyph %c", r)
		}
	}
}

func TestValidate(t *testing.T) {
	if e := base().Validate(); e != nil {
		t.Fatal(e)
	}
	good := rows(strings.Repeat("0", Width), Height)
	for name, f := range map[string]func(*Config){
		"display.output_mode":               func(c *Config) { c.Display.Mode = "fb4" },
		"display.scene":                     func(c *Config) { c.Display.Scene = "shell" },
		"display.states.error":              func(c *Config) { c.Display.States.Error = "" },
		"display.brightness.night_max_pct":  func(c *Config) { c.Display.Brightness.Night = 36 },
		"display.brightness.day_pct":        func(c *Config) { c.Display.Brightness.Day = 101 },
		"display.schedule.start":            func(c *Config) { c.Display.Schedule.Start = "24:00" },
		"display.schedule:":                 func(c *Config) { c.Display.Schedule.End = "23:00" },
		"display.clock.font":                func(c *Config) { c.Display.Clock.Font = "../x" },
		"display.clock.color":               func(c *Config) { c.Display.Clock.Color = "red" },
		"display.audio_level.bars":          func(c *Config) { c.Display.Level.Bars = 13 },
		"display.ticker.fields":             func(c *Config) { c.Display.Ticker.Fields = []string{"tts", "tts"} },
		"display.ticker.text: до":           func(c *Config) { c.Display.Ticker.Text = strings.Repeat("Я", 81) },
		"display.ticker.text: допустимы":    func(c *Config) { c.Display.Ticker.Text = "<script>" },
		"display.ticker.text: допустимы б":  func(c *Config) { c.Display.Ticker.Text = "/data/local" },
		"display.ticker.speed_px_s":         func(c *Config) { c.Display.Ticker.Speed = 0 },
		"display.custom_bitmap.fps":         func(c *Config) { c.Display.Bitmap.FPS = 11 },
		"display.custom_bitmap.palette:":    func(c *Config) { c.Display.Bitmap.Palette = nil },
		"display.custom_bitmap.palette[0]":  func(c *Config) { c.Display.Bitmap.Palette = []string{"#12345"} },
		"display.custom_bitmap.frames: нуж": func(c *Config) { c.Display.Bitmap.Frames = [][]string{good, good, good, good, good} },
		"display.custom_bitmap.frames: сце": func(c *Config) { c.Display.States.Idle = "custom_bitmap" },
		"display.custom_bitmap.frames[0]: ": func(c *Config) { c.Display.Bitmap.Frames = [][]string{good[:15]} },
		"display.custom_bitmap.frames[1]: ": func(c *Config) { c.Display.Bitmap.Frames = [][]string{good, rows(good[0], 17)} },
		"display.custom_bitmap.frames[0][0]: нужно": func(c *Config) {
			c.Display.Bitmap.Frames = [][]string{rows(strings.Repeat("0", 26), Height)}
		},
		"display.custom_bitmap.frames[0][0]: нет": func(c *Config) {
			c.Display.Bitmap.Frames = [][]string{rows(strings.Repeat("2", Width), Height)}
		},
		"ring.states.idle.pattern":         func(c *Config) { c.Ring.States.Idle.Pattern = "strobe" },
		"ring.states.thinking.color":       func(c *Config) { c.Ring.States.Thinking.Color = "#GGGGGG" },
		"ring.states.guest.speed":          func(c *Config) { c.Ring.States.Guest.Speed = 11 },
		"ring.states.night.brightness_pct": func(c *Config) { c.Ring.States.Night.Brightness = -1 },
		"ring.brightness.night_max_pct":    func(c *Config) { c.Ring.Brightness.Night = 90 },
	} {
		c := base()
		f(&c)
		if e := c.Validate(); e == nil || !strings.HasPrefix(e.Error(), name) {
			t.Errorf("%s: got %v", name, e)
		}
	}
	c := base()
	c.Display.States.Idle = "custom_bitmap"
	c.Display.Bitmap.Frames = [][]string{good, good, good, good}
	if e := c.Validate(); e != nil {
		t.Fatal(e)
	}
}

func TestEveryCombination(t *testing.T) {
	c := base()
	c.Display.Bitmap.Frames = [][]string{rows(strings.Repeat("01", 12)+"1", Height)}
	c.Display.Auto = false
	for _, sc := range Scenes {
		for _, st := range Names {
			for _, p := range Patterns {
				c.Display.Scene = sc
				e := Effect{p, "#FFFFFF", 10, 100}
				c.Ring.States = ByState[Effect]{e, e, e, e, e, e, e, e, e}
				for i := range 12 {
					f := Render(c, Input{State: st, At: noon, Phase: time.Duration(i) * 173 * time.Millisecond})
					if f.RefreshMS < 50 || f.RefreshMS > 1000 || (sc == "off") != (peak(f.Screen[:]) == 0) || p == "off" && peak(f.Ring[:]) != 0 {
						t.Fatal(sc, st, p, i, f.RefreshMS)
					}
				}
			}
		}
	}
}

func TestNightLimit(t *testing.T) {
	c := base()
	c.Display.Brightness = Brightness{100, 12}
	c.Ring.Brightness = Brightness{100, 10}
	e := Effect{"solid", "#FFFFFF", 10, 100}
	c.Ring.States = ByState[Effect]{e, e, e, e, e, e, e, e, e}
	late := time.Date(2026, 12, 29, 23, 30, 0, 0, zone)
	for _, st := range Names {
		for i := range 20 {
			f := Render(c, Input{State: st, At: late, Phase: time.Duration(i) * 97 * time.Millisecond})
			if !f.Night || peak(f.Screen[:]) > 31 || peak(f.Ring[:]) != 26 || f.ScreenPct > 12 || f.RingPct > 10 {
				t.Fatal(st, f.Night, peak(f.Screen[:]), peak(f.Ring[:]))
			}
		}
	}
	if f := Render(c, Input{State: "idle", At: noon}); f.Night || f.ScreenPct != 100 {
		t.Fatal("day")
	}
	if f := Render(c, Input{State: "idle", At: noon, Night: true}); !f.Night || f.ScreenPct != 12 {
		t.Fatal("voice night mode")
	}
	c.Display.Brightness.Day = 5
	if f := Render(c, Input{State: "idle", At: late}); f.ScreenPct != 5 {
		t.Fatal("night must not raise brightness")
	}
	c.Display.Schedule.Off, c.Ring.Off = true, true
	if f := Render(c, Input{State: "speaking", At: late}); peak(f.Screen[:]) != 0 || peak(f.Ring[:]) != 0 || f.Scene != "off" {
		t.Fatal("off at night")
	}
}

func TestModes(t *testing.T) {
	c := base()
	in := Input{State: "thinking", At: noon, Phase: 300 * time.Millisecond}
	if f := Render(c, in); f.Source != "engine" || peak(f.Screen[:]) == 0 || peak(f.Ring[:]) == 0 {
		t.Fatal("preview")
	}
	for mode, source := range map[string]string{Disabled: "disabled", Native: "sdk"} {
		c.Display.Mode = mode
		if f := Render(c, in); f.Source != source || peak(f.Screen[:]) != 0 || peak(f.Ring[:]) != 0 {
			t.Fatal(mode)
		}
	}
}

func TestSceneFollowsState(t *testing.T) {
	c := base()
	for st, want := range map[string]string{"idle": "clock", "listening": "jarvis_state", "thinking": "jarvis_state", "speaking": "audio_level", "error": "jarvis_state", "night": "clock", "": "clock"} {
		if f := Render(c, Input{State: st, At: noon}); f.Scene != want {
			t.Fatal(st, f.Scene)
		}
	}
	if f := Render(c, Input{State: "speaking", At: noon}); f.Level != "synthetic" || f.Data != "synthetic" {
		t.Fatal("synthetic level must be labelled")
	}
	if f := Render(c, Input{State: "speaking", At: noon, Level: []float64{1}}); f.Level != "live" || f.Data != "ok" {
		t.Fatal("live level")
	}
	c.Display.Auto = false
	c.Display.Scene = "weather"
	if f := Render(c, Input{State: "error", At: noon}); f.Scene != "weather" || f.Data != "missing" {
		t.Fatal("manual scene")
	}
	if f := Render(c, Input{At: noon, Sky: Sky{true, -12, "snowy"}}); f.Data != "ok" {
		t.Fatal("weather")
	}
}

func TestDump(t *testing.T) {
	if os.Getenv("JC_DUMP") == "" {
		t.Skip()
	}
	c := base()
	c.Display.Brightness.Day, c.Ring.Brightness.Day = 100, 100
	show := func(n string, f Frame) { fmt.Printf("--- %s\n%s|\n", n, dump(f)) }
	for _, s := range Names {
		x := c
		x.Display.States = ByState[string]{"jarvis_state", "jarvis_state", "jarvis_state", "jarvis_state", "jarvis_state", "jarvis_state", "jarvis_state", "jarvis_state", "jarvis_state"}
		show(s, Render(x, Input{State: s, At: noon, Phase: 700 * time.Millisecond}))
	}
	c.Display.Auto = false
	in := Input{State: "speaking", At: noon, Phase: 5 * time.Second, Sky: Sky{true, -12, "snowy"}, Model: "GigaChat-2-Pro", Voice: "Piper", Spotify: "пауза"}
	for _, s := range []string{"clock", "weather", "audio_level", "ticker"} {
		c.Display.Scene = s
		show(s, Render(c, in))
	}
	c.Display.Scene, c.Display.Clock.Font, c.Display.Clock.Date = "clock", "3x5", true
	show("clock-date", Render(c, in))
	c.Display.Scene, c.Display.Level.Style = "audio_level", "wave"
	show("wave", Render(c, in))
}
