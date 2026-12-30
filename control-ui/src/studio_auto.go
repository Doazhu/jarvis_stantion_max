package main

import (
	"bufio"
	"context"
	"encoding/binary"
	"jarviscontrol/led"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

var reactions = [...]string{"idle", "listening", "thinking", "speaking", "timer"}

type themeLoop struct {
	cancel  context.CancelFunc
	gifs    map[string][]byte
	active  string
	timerOK bool
	timer   led.Clip
	left    int
	due     time.Time
	refresh time.Time
	sent    time.Time
	retried bool
}

func parseTheme(data []byte) map[string][]byte {
	var clips map[string]led.Clip
	if len(data) > led.MaxBytes || !requireExact(data, &clips) || len(clips) != len(reactions) {
		return nil
	}
	out := make(map[string][]byte)
	for _, name := range reactions {
		clip := clips[name]
		if len(clip.Frames) > 12 {
			return nil
		}
		gif, err := clip.Encode()
		if err != nil {
			return nil
		}
		out[name] = gif
	}
	return out
}

func walkFields(b []byte, visit func(uint64, byte, uint64, []byte) bool) bool {
	for len(b) > 0 {
		tag, n := binary.Uvarint(b)
		if n <= 0 || tag < 8 || tag>>3 > 1<<29-1 {
			return false
		}
		b = b[n:]
		var v uint64
		var payload []byte
		kind := byte(tag & 7)
		switch kind {
		case 0, 2:
			v, n = binary.Uvarint(b)
			if n <= 0 {
				return false
			}
			b = b[n:]
			if kind == 2 {
				if v > uint64(len(b)) {
					return false
				}
				payload, b = b[:v], b[v:]
			}
		case 1, 5:
			size := 8
			if kind == 5 {
				size = 4
			}
			if len(b) < size {
				return false
			}
			b = b[size:]
		default:
			return false
		}
		if !visit(tag>>3, kind, v, payload) {
			return false
		}
	}
	return true
}

func timerRunning(b []byte, now time.Time) (bool, bool) {
	n, ok := timerSeconds(b, now)
	return n >= 0 && ok, ok
}

func timerSeconds(b []byte, now time.Time) (int, bool) {
	left := -1
	ok := walkFields(b, func(id uint64, k byte, _ uint64, p []byte) bool {
		if id != 4 {
			return true
		}
		var a [12]uint64
		if k != 2 || !walkFields(p, func(f uint64, t byte, v uint64, _ []byte) bool {
			switch f {
			case 2, 3, 4, 5, 6, 9, 11:
				if t != 0 {
					return false
				}
				a[f] = v
			}
			return true
		}) {
			return false
		}
		if a[6] != 0 || a[11] != 0 {
			return true
		}
		start, duration := a[2], a[3]
		if start >= 1e15 {
			start /= 1000000
		} else if start >= 1e12 {
			start /= 1000
		}
		remaining := int64(a[4])
		if a[5] != 0 {
			remaining = 0
		} else if start > 0 && duration > 0 {
			if start > uint64(now.Unix()) || duration > 1<<32 {
				return true
			}
			remaining = int64(start+duration) - now.Unix()
		} else if remaining == 0 {
			remaining = int64(duration)
		}
		if remaining >= 0 && (remaining > 0 || a[5] != 0) && (left < 0 || remaining < int64(left)) {
			left = int(remaining)
		}
		return true
	})
	if !ok {
		return -1, false
	}
	return left, true
}

const alarmsFile = "/data/data/com.yandex.io.sdk/files/data/alarms.dat"

func readTimer() (int, bool) {
	f, e := os.OpenFile(alarmsFile, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if e != nil {
		return -1, os.IsNotExist(e)
	}
	defer f.Close()
	info, e := f.Stat()
	if e != nil || !info.Mode().IsRegular() {
		return -1, false
	}
	b, e := readLimit(f, 256<<10)
	if e != nil {
		return -1, false
	}
	return timerSeconds(b, time.Now())
}

func aliceEvent(line string) string {
	prefix, state, ok := strings.Cut(line, "] onAliceStateChanged: ")
	if !ok || !strings.Contains(prefix, "alice_state_machine.cpp:") {
		return ""
	}
	// BUSY and SPEAKING can carry comma-delimited SDK metadata. Only
	// the exact state token belongs in the display pipeline.
	state, _, _ = strings.Cut(state, ",")
	switch strings.TrimSpace(state) {
	case "IDLE", "NONE", "SHAZAM":
		return "idle"
	case "LISTENING":
		return "listening"
	case "BUSY":
		return "thinking"
	case "SPEAKING":
		return "speaking"
	}
	return ""
}

var bindReader = func(*exec.Cmd) {}

func watchAlice(ctx context.Context, events chan<- string) {
	defer close(events)
	cmd := exec.CommandContext(ctx, "/system/bin/logcat", "-b", "main", "-v", "raw", "-T", "1", "-e", "onAliceStateChanged:", "-s", "quark-native:I")
	bindReader(cmd)
	out, err := cmd.StdoutPipe()
	if err != nil || cmd.Start() != nil {
		return
	}
	defer cmd.Wait()
	scanner := bufio.NewScanner(out)
	for scanner.Scan() {
		if state := aliceEvent(scanner.Text()); state != "" {
			select {
			case events <- state:
			case <-ctx.Done():
				return
			}
		}
	}
}

func (s *studioOutput) cancelAuto() {
	if s.auto != nil {
		s.auto.cancel()
		s.auto = nil
	}
}

func (s *studioOutput) switchScene(loop *themeLoop, state string, left int, valid bool) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.auto != loop {
		return false
	}
	now := time.Now()
	loop.timerOK = valid
	previous := loop.left
	loop.left = left
	if state == "idle" && left >= 0 && valid {
		state = "timer"
	}
	same := loop.active == state
	redraw := state == "timer" && ((left == 0 && previous != 0) || left > 0 && (!now.Before(loop.refresh) || previous == 0 || now.Add(time.Duration(left)*time.Second).Sub(loop.due).Abs() > 1500*time.Millisecond))
	retry := same && !loop.retried && s.current != nil && !s.current.fetched() && now.Sub(loop.sent) > 850*time.Millisecond
	if same && !redraw && !retry {
		return true
	}
	data := loop.gifs[state]
	if state == "timer" && len(loop.timer.Frames) > 0 {
		gif, err := countdown(loop.timer, left)
		if err != nil {
			s.reason = "Ошибка отсчёта"
			s.stop()
			return false
		}
		data = gif
		loop.due = now.Add(time.Duration(left) * time.Second)
		loop.refresh = now.Add(29 * time.Second)
		if left == 0 {
			loop.refresh = now.Add(time.Minute)
		}
	}
	s.markFetched()
	if state == "" || !s.draw(data, true) {
		s.reason = "Автопоказ прерван. Проверьте связь с SDK."
		s.stop()
		return false
	}
	loop.sent = now
	loop.retried = retry
	loop.active = state
	s.record(state)
	s.retry = time.Now().Add(15 * time.Second)
	return true
}

func (s *studioOutput) animate(ctx context.Context, loop *themeLoop) {
	ch := make(chan string, 8)
	go s.watch(ctx, ch)
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	state := "idle"
	since := time.Now()
	for {
		select {
		case <-ctx.Done():
			return
		case next, ok := <-ch:
			if !ok {
				s.switchScene(loop, "", -1, false)
				return
			}
			state, since = next, time.Now()
		case <-ticker.C:
			if time.Since(since) > 120*time.Second {
				state = "idle"
			}
		}
		timer, valid := readTimer()
		if !s.switchScene(loop, state, timer, valid) {
			return
		}
	}
}
