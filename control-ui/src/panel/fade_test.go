package panel

import (
	"testing"
	"time"
)

func TestEase(t *testing.T) {
	last := -1.0
	for i := range 101 {
		k := Ease(float64(i) / 100)
		if k <= last || k < 0 || k > 1 {
			t.Fatal(i, k)
		}
		last = k
	}
	if Ease(-1) != 0 || Ease(0) != 0 || Ease(0.5) != 0.5 || Ease(1) != 1 || Ease(2) != 1 || Ease(0.1) > 0.05 || Ease(0.9) < 0.95 {
		t.Fatal("ease")
	}
}
func distance(a, b []byte) int {
	n := 0
	for i := range a {
		n += max(int(a[i]), int(b[i])) - min(int(a[i]), int(b[i]))
	}
	return n
}
func TestBlend(t *testing.T) {
	c := base()
	c.Display.Brightness, c.Ring.Brightness = Brightness{100, 12}, Brightness{100, 10}
	shot := func(state string, night bool) Frame {
		return Render(c, Input{State: state, Night: night, At: noon, Phase: 700 * time.Millisecond})
	}
	for _, a := range Names {
		for _, b := range Names {
			from, to := shot(a, false), shot(b, false)
			first := Blend(c, from, to, 0)
			if to.Night == from.Night && first.Screen != from.Screen || first.RefreshMS != 50 || first.Scene != to.Scene || first.Pattern != to.Pattern || first.ScreenPct != to.ScreenPct {
				t.Fatal(a, b, "начало")
			}
			for _, since := range []time.Duration{-1, Fade, time.Hour} {
				if Blend(c, from, to, since) != to {
					t.Fatal(a, b, "конец")
				}
			}
			left := distance(first.Screen[:], to.Screen[:])
			for i := range 21 {
				since := time.Duration(i) * Fade / 21
				f := Blend(c, from, to, since)
				if f != Blend(c, from, to, since) {
					t.Fatal(a, b, "кадр не повторяется")
				}
				d := distance(f.Screen[:], to.Screen[:])
				if d > left {
					t.Fatal(a, b, i, "скачок назад")
				}
				left = d
			}
		}
	}
}
func TestBlendNight(t *testing.T) {
	c := base()
	c.Display.Brightness, c.Ring.Brightness = Brightness{100, 100}, Brightness{100, 100}
	e := Effect{"solid", "#FFFFFF", 10, 100}
	c.Ring.States = ByState[Effect]{e, e, e, e, e, e, e, e, e}
	day := Render(c, Input{State: "speaking", At: noon, Level: []float64{1}})
	for _, night := range []int{NightCeiling, 12, 1, 0, 100} {
		for _, off := range []bool{false, true} {
			c.Display.Brightness.Night, c.Ring.Brightness.Night = night, night
			c.Display.Schedule.Off, c.Ring.Off = off, off
			top := (255*min(night, NightCeiling) + 99) / 100
			if off {
				top = 0
			}
			for _, state := range Names {
				to := Render(c, Input{State: state, Night: true, At: noon})
				for i := range 20 {
					f := Blend(c, day, to, time.Duration(i)*Fade/20)
					if int(peak(f.Screen[:])) > top || int(peak(f.Ring[:])) > top {
						t.Fatal(night, off, state, i, peak(f.Screen[:]), peak(f.Ring[:]))
					}
				}
			}
		}
	}
	c.Display.Schedule.Off, c.Ring.Off = false, false
	c.Display.Brightness.Day, c.Ring.Brightness.Day = 20, 20
	if f := Blend(c, day, Render(c, Input{State: "idle", At: noon}), 0); peak(f.Screen[:]) > 51 || peak(f.Ring[:]) > 51 {
		t.Fatal("новая дневная яркость")
	}
	c.Display.Mode = Disabled
	if f := Blend(c, day, Render(c, Input{State: "idle", At: noon}), 0); peak(f.Screen[:]) != 0 || peak(f.Ring[:]) != 0 {
		t.Fatal("экран выключен")
	}
}
