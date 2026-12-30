package main

import (
	"bytes"
	"image/gif"
	"io"
	"os"
	"syscall"
	"time"

	"jarviscontrol/led"
)

// Compare only lit positions, not brightness adjusted by the SDK. A sample
// never leaves this function as pixels. No handles are kept between probes.
type frontMask [led.Pixels / 8]byte

func readFrontMask() (frontMask, bool) {
	var m frontMask
	f, err := os.OpenFile(screenPath, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return m, false
	}
	defer f.Close()
	stat, err := f.Stat()
	if err != nil || stat.Mode()&os.ModeCharDevice == 0 {
		return m, false
	}
	var rgb [led.Pixels * 3]byte
	if _, err = io.ReadFull(f, rgb[:]); err != nil {
		return m, false
	}
	for i := range led.Pixels {
		if rgb[3*i]|rgb[3*i+1]|rgb[3*i+2] != 0 {
			m[i/8] |= 1 << (i % 8)
		}
	}
	return m, true
}

type frontCheck struct {
	masks            map[frontMask]bool
	next             time.Time
	attempts, misses int
	known, match     bool
}

func (c *frontCheck) sent(now time.Time, retry bool) {
	n := 0
	if retry {
		n = c.attempts + 1
	}
	*c = frontCheck{attempts: n, next: now.Add(200 * time.Millisecond)}
}

func (c *frontCheck) retry(now, sent time.Time, g *studioGIF, read func() (frontMask, bool)) bool {
	if g == nil || now.Before(c.next) {
		return false
	}
	c.next = now.Add(time.Second)
	if !g.fetched() {
		if now.Sub(sent) < 900*time.Millisecond {
			return false
		}
	} else {
		if read == nil {
			return false
		}
		sample, ok := read()
		if !ok {
			c.known = false
			return false
		}
		if c.masks == nil {
			frames, err := gif.DecodeAll(bytes.NewReader(g.data))
			if err != nil {
				return false
			}
			c.masks = make(map[frontMask]bool, len(frames.Image))
			for _, frame := range frames.Image {
				var mask frontMask
				if len(frame.Pix) != led.Pixels {
					return false
				}
				for i, p := range frame.Pix {
					if p != 0 {
						mask[i/8] |= 1 << (i % 8)
					}
				}
				c.masks[mask] = true
			}
		}
		c.known, c.match = true, c.masks[sample]
		if c.match {
			c.misses = 0
			if now.Sub(sent) > 4*time.Second {
				c.attempts = 0
			}
			return false
		}
		c.misses++
		if c.misses < 2 {
			c.next = now.Add(120 * time.Millisecond)
			return false
		}
	}
	// One quick recovery after SDK takeover. Back off when a native
	// animation retains control. Never spin on an absent download.
	pause := [...]time.Duration{0, time.Second, 3 * time.Second, 10 * time.Second}
	return now.Sub(sent) >= pause[min(c.attempts, len(pause)-1)]
}
