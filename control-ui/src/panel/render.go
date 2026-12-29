package panel

import (
	"math"
	"strconv"
	"strings"
	"time"
)

type rgb [3]float64

func paint(hex string) rgb {
	n, _ := strconv.ParseUint(strings.TrimPrefix(hex, "#"), 16, 32)
	return rgb{float64(n >> 16 & 255), float64(n >> 8 & 255), float64(n & 255)}
}
func (a rgb) mul(k float64) rgb { return rgb{a[0] * k, a[1] * k, a[2] * k} }
func (a rgb) mix(b rgb, k float64) rgb {
	return rgb{a[0] + (b[0]-a[0])*k, a[1] + (b[1]-a[1])*k, a[2] + (b[2]-a[2])*k}
}

type Sky struct {
	OK        bool
	Temp      int
	Condition string
}
type Input struct {
	State   string
	Night   bool
	At      time.Time
	Phase   time.Duration
	Sky     Sky
	Model   string
	Voice   string
	Spotify string
	Level   []float64
}
type Frame struct {
	Screen    [Width * Height * 3]byte
	Ring      [Segments * 3]byte
	Scene     string
	Pattern   string
	Source    string
	Data      string
	Level     string
	Night     bool
	ScreenPct int
	RingPct   int
	RefreshMS int
}

type canvas [Width * Height]rgb

func (c *canvas) set(x, y int, v rgb) {
	if x >= 0 && x < Width && y >= 0 && y < Height {
		c[y*Width+x] = v
	}
}
func (c *canvas) draw(s sprite, x, y int, v rgb) {
	for j, row := range s {
		for i := range len(row) {
			if row[i] == '#' {
				c.set(x+i, y+j, v)
			}
		}
	}
}
func measure(s string) int {
	n := 0
	for _, r := range s {
		if g := glyphs[r]; g != nil {
			n += g.width() + 1
		}
	}
	return max(0, n-1)
}
func (c *canvas) text(s string, x, y int, v rgb) {
	for _, r := range s {
		if g := glyphs[r]; g != nil {
			c.draw(g, x, y, v)
			x += g.width() + 1
		}
	}
}

func limit(day, night int, dark bool) int {
	if dark {
		return min(day, night, NightCeiling)
	}
	return day
}
func wave(sec, period float64) float64 { return 0.5 - 0.5*math.Cos(2*math.Pi*sec/period) }
func synthetic(sec float64, i int) float64 {
	k := float64(i)
	v := 0.5*math.Abs(math.Sin(sec*5.1+k*1.7)) + 0.3*math.Abs(math.Sin(sec*8.3+k*0.9)) + 0.2*math.Abs(math.Sin(sec*2.3+k*2.6))
	return max(0.08, min(1, v))
}

type scene struct {
	c   Config
	in  Input
	sec float64
	f   *Frame
}

func (s scene) level(i, n int) float64 {
	if len(s.in.Level) > 0 {
		s.f.Level = "live"
		return max(0, min(1, s.in.Level[i*len(s.in.Level)/n]))
	}
	if s.in.State == "speaking" || s.in.State == "listening" {
		s.f.Level = "synthetic"
		return synthetic(s.sec, i)
	}
	return 0
}

func (c Config) pick(state string) string {
	if !c.Display.Enabled {
		return "off"
	}
	if !c.Display.Auto {
		return c.Display.Scene
	}
	return c.Display.States.Get(state)
}

func Render(c Config, in Input) Frame {
	f := Frame{Source: "engine", Data: "ok", Level: "none", RefreshMS: 1000}
	f.Night = in.Night || in.State == "night" || c.Display.Schedule.Active(in.At)
	if in.State == "" {
		in.State = "idle"
	}
	if f.Night && in.State == "idle" {
		in.State = "night"
	}
	switch c.Display.Mode {
	case Disabled:
		f.Source, f.Scene, f.Pattern, f.Data = "disabled", "off", "off", "none"
		return f
	case Native:
		f.Source, f.Scene, f.Pattern, f.Data = "sdk", "unknown", "unknown", "none"
		return f
	}
	s := scene{c, in, in.Phase.Seconds(), &f}
	s.screen()
	s.ring()
	return f
}

func (s scene) screen() {
	f, d := s.f, s.c.Display
	f.Scene = s.c.pick(s.in.State)
	f.ScreenPct = limit(d.Brightness.Day, d.Brightness.Night, f.Night)
	if f.Night && d.Schedule.Off {
		f.Scene = "off"
	}
	var p canvas
	switch f.Scene {
	case "clock":
		s.clock(&p)
	case "weather":
		s.weather(&p)
	case "jarvis_state":
		s.state(&p)
	case "audio_level":
		s.bars(&p)
	case "ticker":
		s.ticker(&p)
	case "custom_bitmap":
		s.bitmap(&p)
	default:
		f.Scene, f.ScreenPct = "off", 0
	}
	store(f.Screen[:], p[:], f.ScreenPct)
}
func store(dst []byte, src []rgb, pct int) {
	for i, v := range src {
		for j, x := range v {
			dst[i*3+j] = byte(math.Round(max(0, min(255, x)) * float64(pct) / 100))
		}
	}
}

func (s scene) clock(p *canvas) {
	o := s.c.Display.Clock
	t, v := s.in.At.In(zone), paint(o.Color)
	now := t.Format("1504")
	big := o.Font == "4x6"
	w, h, full := 3, 5, 17
	if big {
		w, h, full = 4, 6, 21
	}
	x, y := (Width-full)/2, (Height-h)/2
	if o.Date {
		y = 2
		date := t.Format("02.01")
		p.text(date, (Width-measure(date))/2, 10, v.mul(0.55))
	}
	for i, r := range now {
		g := glyphs[r]
		if big {
			g = digits[r-'0']
		}
		p.draw(g, x, y, v)
		x += w + 1
		if i == 1 {
			k := 1.0
			if o.Blink {
				k = 0.12 + 0.88*(1-wave(float64(s.in.At.UnixMilli()%2000)/1000, 2))
				s.f.RefreshMS = 125
			}
			p.set(x, y+1, v.mul(k))
			p.set(x, y+h-2, v.mul(k))
			x += 2
		}
	}
}

func (s scene) weather(p *canvas) {
	v, t := paint(s.c.Display.Weather.Color), "--°"
	icon, k := "cloud", 0.25
	if s.in.Sky.OK && KnownCondition(s.in.Sky.Condition) {
		icon, k = conditions[s.in.Sky.Condition], 1
		t = strconv.Itoa(max(-99, min(99, s.in.Sky.Temp))) + "°"
	} else {
		s.f.Data = "missing"
	}
	p.draw(icons[icon], 0, 3, v.mul(k))
	n := measure(t)
	x := 10 + (15-n)/2
	if n > 15 {
		t = strings.TrimSuffix(t, "°")
		x = 10 + (15-measure(t))/2
	}
	p.text(t, x, 5, rgb{235, 240, 255}.mul(max(k, 0.5)))
}

func (s scene) state(p *canvas) {
	v := paint(s.c.Ring.States.Get(s.in.State).Color)
	t := s.sec
	mid := func(name string, k float64) {
		g := icons[name]
		p.draw(g, (Width-g.width())/2, (Height-len(g))/2, v.mul(k))
	}
	s.f.RefreshMS = 100
	switch s.in.State {
	case "listening":
		mid("mic", 1)
		for i := range 3 {
			k := 0.15 + 0.85*wave(t-float64(i)*0.25, 1.2)
			for y := 7 - i; y <= 8+i; y++ {
				p.set(5-2*i, y, v.mul(k))
				p.set(19+2*i, y, v.mul(k))
			}
		}
	case "thinking":
		for i := range 3 {
			k := wave(t-float64(i)*0.22, 1.4)
			p.draw(icons["dot"], 4+7*i, 7-int(math.Round(2*k)), v.mul(0.3+0.7*k))
		}
	case "speaking":
		p.draw(icons["speaker"], 5, 3, v)
		for i := range 3 {
			k := 0.12 + 0.88*wave(t-float64(i)*0.2, 0.9)
			for y := 6 - i; y <= 8+i; y++ {
				p.set(12+3*i, y, v.mul(k))
			}
		}
	case "fallback":
		mid("fallback", 0.45+0.55*wave(t, 2.4))
	case "mute":
		mid("mic", 0.5)
		for i := range 12 {
			p.set(6+i, 2+i, rgb{})
			p.set(7+i, 2+i, v)
		}
		s.f.RefreshMS = 1000
	case "error":
		mid("error", 0.35+0.65*wave(t, 1.6))
	case "night":
		mid("moon", 0.7+0.3*wave(t, 6))
	case "guest":
		mid("guest", 1)
		s.f.RefreshMS = 1000
	default:
		mid("dot", 0.25+0.75*wave(t, 4))
	}
}

func (s scene) bars(p *canvas) {
	o := s.c.Display.Level
	low, high := paint(o.Low), paint(o.High)
	s.f.RefreshMS = 100
	if o.Style == "wave" {
		for x := range Width {
			h := int(math.Round(s.level(x, Width) * 7 * math.Sin(math.Pi*float64(x+1)/(Width+1))))
			for y := range h + 1 {
				v := low.mix(high, float64(y)/7)
				p.set(x, 7-y, v)
				p.set(x, 8+y, v)
			}
		}
	} else {
		w := (Width+1)/o.Bars - 1
		x := (Width - (o.Bars*(w+1) - 1)) / 2
		for i := range o.Bars {
			h := max(1, int(math.Round(s.level(i, o.Bars)*Height)))
			for y := range h {
				for j := range w {
					p.set(x+j, Height-1-y, low.mix(high, float64(y)/(Height-1)))
				}
			}
			x += w + 1
		}
	}
	if s.f.Level == "synthetic" {
		s.f.Data = "synthetic"
	}
}

func clean(s string) string {
	if _, tail, ok := strings.Cut(s, "/"); ok {
		s = tail
	}
	var b strings.Builder
	for _, r := range strings.ToUpper(s) {
		if glyphs[r] != nil && b.Len() < 96 {
			b.WriteRune(r)
		}
	}
	return strings.TrimSpace(b.String())
}
func (s scene) line() string {
	parts := []string{}
	for _, k := range s.c.Display.Ticker.Fields {
		v := map[string]string{"model": s.in.Model, "tts": s.in.Voice, "spotify": s.in.Spotify}[k]
		if v = clean(v); v == "" {
			continue
		}
		if k == "spotify" {
			v = "SPOTIFY: " + v
		}
		parts = append(parts, v)
	}
	if v := clean(s.c.Display.Ticker.Text); v != "" {
		parts = append(parts, v)
	}
	return strings.Join(parts, " · ")
}
func (s scene) ticker(p *canvas) {
	o, t := s.c.Display.Ticker, s.line()
	if t == "" {
		t = "НЕТ ДАННЫХ"
		s.f.Data = "missing"
	}
	n := measure(t)
	x := (Width - n) / 2
	if n > Width {
		x = Width - 1 - int(s.sec*float64(o.Speed))%(n+Width)
		s.f.RefreshMS = 1000 / o.Speed
	}
	p.text(t, x, 5, paint(o.Color))
}

func (s scene) bitmap(p *canvas) {
	b := s.c.Display.Bitmap
	if len(b.Frames) == 0 {
		s.f.Data = "missing"
		return
	}
	row := b.Frames[int(s.sec*float64(b.FPS))%len(b.Frames)]
	pal := make([]rgb, len(b.Palette))
	for i, c := range b.Palette {
		pal[i] = paint(c)
	}
	for y := range Height {
		for x := range Width {
			p.set(x, y, pal[index(row[y][x])])
		}
	}
	if len(b.Frames) > 1 {
		s.f.RefreshMS = 1000 / b.FPS
	}
}

func (s scene) ring() {
	f, c := s.f, s.c.Ring
	e := c.States.Get(s.in.State)
	f.Pattern = e.Pattern
	f.RingPct = limit(c.Brightness.Day*e.Brightness/100, c.Brightness.Night, f.Night)
	if !c.Enabled || f.Night && c.Off || e.Pattern == "off" {
		f.Pattern, f.RingPct = "off", 0
		return
	}
	v, period := paint(e.Color), 6/float64(e.Speed)
	turn := math.Mod(s.sec/period, 1)
	var out [Segments]rgb
	for i := range out {
		k := 1.0
		switch e.Pattern {
		case "breathe":
			k = 0.2 + 0.8*wave(s.sec, period)
		case "comet":
			gap := math.Mod(turn*Segments-float64(i)+Segments, Segments)
			k = max(0, 1-gap/9)
			k *= k
		case "vu_arc":
			k = arc(min(i, Segments-1-i), 12, s.level(0, 1))
		case "split_stereo":
			side, pos := 0, i
			if i >= 12 {
				side, pos = 1, Segments-1-i
			}
			k = arc(pos, 12, s.level(side, 2))
		case "pulse_alert":
			k = 0.06
			if turn < 0.45 {
				k = 1
			}
		}
		out[i] = v.mul(k)
	}
	if e.Pattern != "solid" {
		f.RefreshMS = min(f.RefreshMS, 100)
	}
	store(f.Ring[:], out[:], f.RingPct)
}
func arc(i, n int, level float64) float64 { return max(0.04, min(1, level*float64(n)-float64(i))) }
