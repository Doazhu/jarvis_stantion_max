package panel

import (
	"math"
	"time"
)

const Fade = 400 * time.Millisecond

func Ease(k float64) float64 {
	k = max(0, min(1, k))
	return k * k * (3 - 2*k)
}
func Blend(c Config, from, to Frame, since time.Duration) Frame {
	if to.Source != "engine" || since < 0 || since >= Fade {
		return to
	}
	k := Ease(float64(since) / float64(Fade))
	d, r := c.Display, c.Ring
	blend(to.Screen[:], from.Screen[:], ceiling(d.Brightness, to.Night, d.Schedule.Off), k)
	blend(to.Ring[:], from.Ring[:], ceiling(r.Brightness, to.Night, r.Off), k)
	to.RefreshMS = 50
	return to
}
func ceiling(b Brightness, dark, off bool) int {
	if dark && off {
		return 0
	}
	return limit(b.Day, b.Night, dark)
}
func blend(to, from []byte, pct int, k float64) {
	top := byte(0)
	for _, v := range from {
		top = max(top, v)
	}
	scale := min(1, math.Round(255*float64(pct)/100)/max(1, float64(top)))
	for i, v := range from {
		a := float64(v) * scale
		to[i] = byte(math.Round(a + (float64(to[i])-a)*k))
	}
}
