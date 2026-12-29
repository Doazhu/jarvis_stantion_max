package volume

import (
	"math"
	"time"
)

const (
	Tick = 40 * time.Millisecond
	Rise = 40.0
)

type Step struct {
	At    time.Duration
	Index int
}

func Plan(from, to int, length, tick time.Duration) []Step {
	from, to = clamp(from, 0, Max), clamp(to, 0, Max)
	if from == to {
		return nil
	}
	if tick <= 0 {
		tick = Tick
	}
	low, high := StationDB(max(from, 1)), StationDB(max(to, 1))
	if to > from {
		length = max(length, time.Duration((high-low)/Rise*float64(time.Second)))
	}
	count := int(length / tick)
	if count <= 1 {
		return []Step{{Index: to}}
	}
	steps := make([]Step, 0, min(count, Max))
	last := from
	for i := 1; i <= count; i++ {
		index := to
		if i < count {
			index = nearest(low + (high-low)*float64(i)/float64(count))
			if to > from {
				index = clamp(index, last, to)
			} else {
				index = clamp(index, max(to, 1), max(last, 1))
			}
		}
		if index != last {
			steps = append(steps, Step{At: length * time.Duration(i) / time.Duration(count), Index: index})
			last = index
		}
	}
	return steps
}

type Fader struct {
	now, goal, step float64
	rate            int
}

func NewFader(rate int, percent float64) *Fader {
	return &Fader{now: percent, goal: percent, rate: rate}
}

func (f *Fader) To(percent float64, length time.Duration) {
	f.goal = math.Max(0, math.Min(Max, percent))
	frames := length.Seconds() * float64(f.rate)
	if frames < 1 {
		f.now, f.step = f.goal, 0
		return
	}
	f.step = (f.goal - f.now) / frames
}

func (f *Fader) Settled() bool { return f.now == f.goal }

func (f *Fader) S16(pcm []byte, channels int) {
	width := channels * 2
	gain := Gain(f.now)
	for at := 0; at+width <= len(pcm); at += width {
		if f.now != f.goal {
			f.now += f.step
			if f.step >= 0 && f.now >= f.goal || f.step <= 0 && f.now <= f.goal {
				f.now = f.goal
			}
			gain = Gain(f.now)
		}
		for c := at; c < at+width; c += 2 {
			v := math.Round(float64(int16(uint16(pcm[c])|uint16(pcm[c+1])<<8)) * gain)
			s := uint16(int16(math.Max(math.MinInt16, math.Min(math.MaxInt16, v))))
			pcm[c], pcm[c+1] = byte(s), byte(s>>8)
		}
	}
}
