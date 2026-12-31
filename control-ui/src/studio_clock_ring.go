package main

import (
	"context"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// draw_led_screen causes an SDK speech pulse even during silent clocks.
// Suppress only the known pulse and only on explicitly provisioned devices.
// fb5 is sampled read-only. The separate backlight accepts one scalar.
const ringBacklight = "/sys/class/backlight/fb5/brightness"

type ringSample [24 * 3]byte

func (rgb ringSample) clockPulse() bool {
	if rgb == (ringSample{}) {
		return true
	} // pre-dim before a new clock
	// BGR. The factory speech loop has 19 violet pixels and 5 pink
	// highlights at indexes 10..14 in device order. All channels fade at the same rate.
	peak := int(rgb[0])
	if peak < 16 {
		return false
	}
	for i := range 24 {
		b, g, r := int(rgb[3*i]), int(rgb[3*i+1]), int(rgb[3*i+2])
		if g > peak/10+2 || g < peak/32 {
			return false
		}
		if i >= 10 && i <= 14 {
			if b < peak*8/10 || b > peak || r < peak*7/10 || r > peak {
				return false
			}
		} else if b != peak || 2*r < peak-4 || 2*r > peak+4 {
			return false
		}
	}
	return true
}

func readClockPulse() bool {
	f, e := os.OpenFile(ringPath, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if e != nil {
		return false
	}
	defer f.Close()
	i, e := f.Stat()
	if e != nil || i.Mode()&os.ModeCharDevice == 0 {
		return false
	}
	var sample ringSample
	_, e = io.ReadFull(f, sample[:])
	return e == nil && sample.clockPulse()
}

func backlightLevel() (int, error) {
	f, e := os.OpenFile(ringBacklight, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if e != nil {
		return 0, e
	}
	defer f.Close()
	raw, e := readLimit(f, 16)
	if e != nil {
		return 0, e
	}
	n, e := strconv.Atoi(strings.TrimSpace(string(raw)))
	if e != nil || n < 0 || n > 255 {
		return 0, errInvalid
	}
	return n, nil
}

func setBacklight(level int) error {
	if level < 0 || level > 255 {
		return errInvalid
	}
	f, e := os.OpenFile(ringBacklight, os.O_WRONLY|syscall.O_NOFOLLOW, 0)
	if e != nil {
		return e
	}
	_, err := io.WriteString(f, strconv.Itoa(level)+"\n")
	if e = f.Close(); err != nil {
		return err
	}
	return e
}

// A blocked reader returns the saved level on EOF, including when Android
// kills the parent without running its shutdown handler. No polling, no
// inherited session or credentials, and no override of another nonzero level.
func restoreOnExit(level int) (func(), error) {
	return monitorBacklight("/system/bin/sh", ringBacklight, level)
}

func monitorBacklight(shell, path string, level int) (func(), error) {
	r, w, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	cmd := exec.Command(shell, "-c", `
		IFS= read -r line || :
		IFS= read -r value <"$1" || exit 1
		if [ "$value" = 0 ]; then printf '%s\n' "$2" >"$1"; fi
	`, "ring-restore", path, strconv.Itoa(level))
	cmd.Env = []string{"PATH=/system/bin"}
	cmd.Stdin = r
	if err = cmd.Start(); err != nil {
		w.Close()
		return nil, err
	}
	return func() { w.Close(); _ = cmd.Wait() }, nil
}

type clockRing struct {
	pulse    func() bool
	level    func() (int, error)
	set      func(int) error
	guard    func(int) (func(), error)
	release  func()
	original int
	paused   bool
}

func newClockRing(dir string) *clockRing {
	b, err := safeRead(dir+"/quiet-clock.enabled", 8, 0600)
	if err != nil || string(b) != "v1\n" || os.Geteuid() != 0 {
		return nil
	}
	return &clockRing{pulse: readClockPulse, level: backlightLevel, set: setBacklight, guard: restoreOnExit}
}

// Called with the display lock held. Respect an external change to the
// backlight until this clock session ends. Never blank an unknown signal.
func (r *clockRing) update(clock bool) {
	if r == nil {
		return
	}
	if !clock {
		r.paused = false
	}
	quiet := clock && !r.paused && r.pulse()
	if !quiet && r.release == nil {
		return
	}
	level, err := r.level()
	if r.release != nil {
		if err == nil && level == 0 && quiet {
			return
		}
		if err == nil && level == 0 {
			_ = r.set(r.original)
		} else if clock {
			r.paused = true
		}
		r.release()
		r.release = nil
		return
	}
	if err != nil || level == 0 {
		return
	}
	release, e := r.guard(level)
	if e != nil {
		r.paused = true
		return
	}
	if r.set(0) != nil {
		release()
		r.paused = true
		return
	}
	r.release, r.original = release, level
}

func (s *studioOutput) showingClock() bool {
	l := s.clock
	if l == nil || s.reset || l.overlay != "" || s.current == nil {
		return false
	}
	p := l.program
	return p == nil || p.active == "clock" && p.voice == "" && !p.alarm
}

// Poll the hardware pattern even when the clock itself needs no update.
// Disconnecting the hub doesn't end the local clock. Stopping the agent
// releases its finite GIF first, with the profile left intact for restart.
func (s *studioOutput) monitorClockRing(ctx context.Context) {
	if s.ring == nil {
		return
	}
	ticker := time.NewTicker(120 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			s.mu.Lock()
			defer s.mu.Unlock()
			r := s.ring
			s.ring = nil
			if r.release != nil && s.showingClock() {
				if s.clock.cancel != nil {
					s.clock.cancel()
				}
				if s.endGIF() {
					select {
					case <-s.current.got:
						time.Sleep(150 * time.Millisecond)
					case <-time.After(time.Second):
					}
				}
			}
			r.update(false)
			return
		case <-ticker.C:
			s.mu.Lock()
			s.ring.update(s.showingClock())
			s.mu.Unlock()
		}
	}
}
