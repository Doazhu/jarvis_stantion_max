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
	found := false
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
		if a[5] != 0 || duration > 0 && (start == 0 || int64(start) <= now.Unix() && now.Unix()-int64(start) < int64(duration)) || duration == 0 && a[4] > 0 {
			found = true
		}
		return true
	})
	return found && ok, ok
}

const alarmsFile = "/data/data/com.yandex.io.sdk/files/data/alarms.dat"

func readTimer() (bool, bool) {
	f, e := os.OpenFile(alarmsFile, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if e != nil {
		return false, os.IsNotExist(e)
	}
	defer f.Close()
	info, e := f.Stat()
	if e != nil || !info.Mode().IsRegular() {
		return false, false
	}
	b, e := readLimit(f, 256<<10)
	if e != nil {
		return false, false
	}
	return timerRunning(b, time.Now())
}

func aliceEvent(line string) string {
	prefix, state, ok := strings.Cut(line, "] onAliceStateChanged: ")
	if !ok || !strings.Contains(prefix, "alice_state_machine.cpp:") {
		return ""
	}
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

func (s *studioOutput) switchScene(loop *themeLoop, state string, timer, valid bool) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.auto != loop {
		return false
	}
	loop.timerOK = valid
	if state == "idle" && timer {
		state = "timer"
	}
	if state == loop.active {
		return true
	}
	if state == "" || !s.draw(loop.gifs[state], true) {
		s.reason = "Автопоказ прерван. Проверьте связь с SDK."
		s.stop()
		return false
	}
	loop.active = state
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
				s.switchScene(loop, "", false, false)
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
