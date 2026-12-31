package studio

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode"

	"jarviscontrol/panel"
)

// DialInput is a snapshot for a short sequence. Time comes from each frame,
// so a sequence can span a new minute, day or night-mode boundary.
type DialInput struct {
	Temperature   *float64
	Weather       [5]byte
	Expires       time.Time
	TimerEnd      time.Time
	Status, Track string
}

type dialFrame struct {
	pixels [Width * Height]byte
	gain   float64
}

func (f *dialFrame) level(k float64) byte {
	v := f.gain * k
	if v <= 0 {
		return 0
	}
	return byte(max(1, math.Round(255*v*math.Sqrt(v))))
}

func lineWidth(font, text string) int {
	w := 0
	for _, c := range text {
		w += len(panel.ClockGlyph(font, unicode.ToUpper(c))[0]) + 1
	}
	return max(0, w-1)
}

func (f *dialFrame) write(font, text string, x, y, left, right int, k float64) {
	level := f.level(k)
	for _, c := range text {
		g := panel.ClockGlyph(font, unicode.ToUpper(c))
		if x >= right {
			break
		}
		for j, row := range g {
			for i := 0; i < len(row); i++ {
				if row[i] == '#' && x+i >= left && x+i < right {
					f.pixels[(y+j)*Width+x+i] = level
				}
			}
		}
		x += len(g[0]) + 1
	}
}

var days = [...]string{"воскресенье", "понедельник", "вторник", "среда", "четверг", "пятница", "суббота"}
var shortDays = [...]string{"вс", "пн", "вт", "ср", "чт", "пт", "сб"}

func (d Dial) widget(name string, t time.Time, in DialInput, w int) string {
	switch name {
	case "date":
		return t.Format("02.01")
	case "weekday":
		day := days[t.Weekday()]
		if lineWidth("", day) > w {
			return shortDays[t.Weekday()]
		}
		return day
	case "seconds":
		return t.Format("05")
	case "temp":
		if in.Temperature == nil || !t.Before(in.Expires) {
			return "--°"
		}
		v := strconv.Itoa(int(math.Floor(*in.Temperature + .5)))
		if lineWidth("", v+"°") <= w {
			return v + "°"
		}
		return v
	case "status":
		return in.Status
	case "track":
		return in.Track
	case "timer":
		if t.Before(in.TimerEnd) {
			n := int(math.Ceil(in.TimerEnd.Sub(t).Seconds()))
			return fmt.Sprintf("%d:%02d", n/60, n%60)
		}
	case "text":
		return d.Text.Value
	}
	return ""
}

type dialLine struct {
	value string
	size  int
	speed float64
	icon  [5]byte
}

func (f *dialFrame) widgets(lines []dialLine, width, rows, y, rotate int, t time.Time) {
	if len(lines) == 0 {
		return
	}
	var spans [9]float64
	count := (len(lines) + rows - 1) / rows
	total := 0.
	for i := range count {
		span := float64(rotate)
		for _, line := range lines[i*rows : min(len(lines), (i+1)*rows)] {
			if line.size > width {
				span = max(span, float64(line.size+width)/line.speed)
			}
		}
		spans[i] = span
		total += span
	}
	at := math.Mod(float64(t.UnixMilli())/1000, total)
	group := 0
	for group < count-1 && at >= spans[group] {
		at -= spans[group]
		group++
	}
	k := 1.
	if count > 1 {
		v := min(1, min(at, spans[group]-at)/.45)
		k = v * v * (3 - 2*v)
	}
	visible := lines[group*rows : min(len(lines), (group+1)*rows)]
	if rows == 2 && len(visible) == 1 {
		y = 5
	}
	left := Width - width
	for i, line := range visible {
		x := left + (width-line.size)/2
		if line.size > width {
			x = Width - int(math.Round(math.Mod(at*line.speed+float64(width)*.72, float64(width+line.size))))
		}
		if line.icon != ([5]byte{}) {
			for j, b := range line.icon {
				for col := 0; col < 7; col++ {
					if x+col >= left && x+col < Width && b&(64>>col) != 0 {
						f.pixels[(y+i*8+j)*Width+x+col] = f.level(.8 * k)
					}
				}
			}
			x += 8
		}
		f.write("", line.value, x, y+i*8, left, Width, .8*k)
	}
}

// BrightnessAt is shared by the dial, reaction clips and native transitions.
// t is wall time on the Station, independent of the browser's preview mode.
func (d Dial) BrightnessAt(t time.Time) (gain int, night bool) {
	s := d.Screen.Schedule
	night = (panel.Schedule{Enabled: s.Enabled, Start: s.Start, End: s.End}).Active(t)
	gain = d.Screen.Brightness
	if night {
		gain = min(gain, d.Screen.NightMax)
	}
	return
}

// Frame uses the same 25×16 layout, gamma and wall-clock phase as drawFace.
// Callers supply a validated dial and the Station's local wall time.
func (d Dial) Frame(t time.Time, in DialInput) [Width * Height]byte {
	brightness, _ := d.BrightnessAt(t)
	f := dialFrame{gain: float64(brightness) / 100}
	hh, mm := t.Format("15"), t.Format("04")
	if d.Clock.Hours == 12 {
		hh = t.Format("3")
	}
	frac := float64(t.Nanosecond()) / 1e9
	dots := 1.
	switch d.Clock.Colon {
	case "blink":
		if frac >= .5 {
			dots = 0
		}
	case "breathe":
		dots = .6 + .4*math.Cos(2*math.Pi*frac)
	}
	font := d.Clock.Font
	width, rows, widgetY, barY, barK := Width, 1, 9, 15, .55
	if font == "compact" {
		width, rows, widgetY, barK = 14, 2, 1, .6
	}
	if font == "large" {
		widgetY, barY = 11, 10
	}
	minute := false
	lines := make([]dialLine, 0, len(d.Widgets))
	for _, name := range d.Widgets {
		if name == "minute" {
			minute = true
			continue
		}
		v := d.widget(name, t, in, width)
		if strings.TrimSpace(v) == "" {
			continue
		}
		speed := 45
		if name == "text" {
			speed = d.Text.Speed
		}
		line := dialLine{value: v, size: lineWidth("", v), speed: 2 + float64(speed)*.3}
		if name == "temp" && in.Temperature != nil && t.Before(in.Expires) && in.Weather != ([5]byte{}) {
			line.icon = in.Weather
			line.size += 8
		}
		lines = append(lines, line)
	}
	if font == "compact" {
		f.write("4x6", hh, 9-lineWidth("4x6", hh), 0, 0, 9, 1)
		f.write("4x6", mm, 0, 9, 0, 9, 1)
		f.pixels[7*Width+2], f.pixels[7*Width+6] = f.level(dots), f.level(dots)
	} else {
		h := len(panel.ClockGlyph(font, '0'))
		y := 1
		if len(lines) == 0 {
			y = (Height - h) / 2
			if minute {
				y--
			}
		} else if font == "large" {
			y = 0
		}
		x := (Width - lineWidth(font, hh+":"+mm)) / 2
		sep := x + lineWidth(font, hh) + 1
		f.write(font, hh, x, y, 0, Width, 1)
		f.write(font, ":", sep, y, 0, Width, dots)
		f.write(font, mm, sep+2, y, 0, Width, 1)
	}
	f.widgets(lines, width, rows, widgetY, d.RotateS, t)
	if minute {
		progress := (float64(t.Second()) + frac) * float64(width) / 60
		for i := range width {
			f.pixels[barY*Width+Width-width+i] = f.level(barK * max(.13, min(1, progress-float64(i))))
		}
	}
	return f.pixels
}
