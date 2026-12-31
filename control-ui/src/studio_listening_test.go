package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"image/gif"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"

	"jarviscontrol/led"
)

// The event animation, its native prelude and the clock use the same wall
// time, including midnight and the exact minute a brightness cap expires.
func TestListeningSchedule(t *testing.T) {
	p := testProgram(t)
	l := p.loop().program
	l.voice = "listening"
	l.voiceUntil = time.Date(2031, 1, 1, 0, 0, 0, 0, msk)
	for _, v := range []struct{ h, m, gain int }{{22, 59, 90}, {23, 0, 15}, {0, 0, 15}, {6, 59, 15}, {7, 0, 90}} {
		now := time.Date(2026, 12, 31, v.h, v.m, 0, 0, msk).UTC()
		gain, night := p.Dial.BrightnessAt(now)
		expect(t, gain == v.gain && night == (gain == 15))
		scene, level := l.scene(now, "")
		expect(t, scene == "listening" && level == gain)
		s := &studioOutput{clock: p.loop()}
		expect(t, s.listeningTarget(now).gain == gain)
	}
	now := time.Date(2026, 12, 31, 0, 0, 0, 0, msk)
	p.Dial.Screen.Brightness = 9
	gain, _ := p.Dial.BrightnessAt(now)
	expect(t, gain == 9)
	p.Dial.Screen.Brightness = 90
	p.Dial.Screen.Schedule.Enabled = false
	gain, night := p.Dial.BrightnessAt(now)
	expect(t, gain == 90 && !night)
}

func TestListeningCadence(t *testing.T) {
	src := testProgram(t).Clips["listening"]
	src.Delays = []int{17, 29}
	src.Frames[1] = base64.StdEncoding.EncodeToString(make([]byte, led.Pixels))
	for _, gain := range []int{0, 15, 90, 100} {
		img, err := renderListening(src, gain)
		mustOK(t, err)
		for i, b := range img {
			g, e := gif.DecodeAll(bytes.NewReader(b))
			mustOK(t, e)
			expect(t, g.LoopCount == 0 && len(g.Image) == []int{38, 63, 167}[i])
			var brightest byte
			blank := false
			for j, f := range g.Image {
				expect(t, g.Delay[j] == 2 && g.Disposal[j] == gif.DisposalNone && f.Rect.Dx() == 25 && f.Rect.Dy() == 16)
				level := slices.Max(f.Pix)
				brightest = max(brightest, level)
				blank = blank || level == 0
			}
			expect(t, blank && brightest == map[int]byte{0: 0, 15: 15, 90: 218, 100: 255}[gain])
		}
	}
	for _, gain := range []int{-1, 101} {
		_, err := renderListening(src, gain)
		expect(t, err != nil)
	}
	_, err := renderListening(led.Clip{}, 90)
	expect(t, err != nil)
}

func listeningFixture(t *testing.T) (*listeningStore, string, listeningImages) {
	t.Helper()
	root := t.TempDir()
	mustOK(t, os.Chmod(root, 0700))
	s := &listeningStore{dir: root + "/listening", sdk: root + "/sdk", label: func(_ *os.File, l string, _ bool) error {
		if l != "test" {
			return errPerm
		}
		return nil
	}}
	out := s.sdk + "/com.yandex.io.sdk/files/system/frontal_animation/25x16/oknix"
	mustOK(t, os.MkdirAll(out, 0700))
	mustOK(t, os.Mkdir(s.dir, 0700))
	m := listeningManifest{UID: uint32(os.Geteuid()), GID: uint32(os.Getegid()), Label: "test"}
	var orig listeningImages
	for i, part := range listeningParts {
		orig[i] = []byte("factory" + strconv.Itoa(i))
		if i == 2 {
			orig[i] = bytes.Repeat([]byte{0x3b}, 218362)
		}
		m.Stock[i] = sum(orig[i])
		for _, d := range []string{s.dir, out} {
			mustOK(t, os.WriteFile(filepath.Join(d, part.name), orig[i], 0600))
		}
	}
	m.Current = m.Stock
	mustOK(t, s.save(m))
	return s, out, orig
}

func checkListening(t *testing.T, dir string, want listeningImages) {
	t.Helper()
	files, err := os.ReadDir(dir)
	mustOK(t, err)
	expect(t, len(files) == len(listeningParts))
	for i, p := range listeningParts {
		b, e := os.ReadFile(filepath.Join(dir, p.name))
		mustOK(t, e)
		if !bytes.Equal(b, want[i]) {
			t.Fatal("mismatch", p.name)
		}
	}
}

func TestListeningRecover(t *testing.T) {
	s, out, orig := listeningFixture(t)
	clip := testProgram(t).Clips["listening"]
	first, e := renderListening(clip, 15)
	mustOK(t, e)
	next, e := renderListening(clip, 90)
	mustOK(t, e)
	mustOK(t, s.sync(first))
	checkListening(t, out, first)
	name := filepath.Join(out, listeningParts[0].name)
	fi, e := os.Stat(name)
	mustOK(t, e)
	mustOK(t, s.sync(first))
	st, e := os.Stat(name)
	mustOK(t, e)
	expect(t, os.SameFile(fi, st))
	// SDK reinstalls a stock transition on startup.
	mustOK(t, os.WriteFile(name, orig[0], 0600))
	mustOK(t, s.sync(first))
	checkListening(t, out, first)
	// Crash between two renames, then a different profile on reboot.
	m, e := s.state()
	mustOK(t, e)
	for i, b := range next {
		m.Pending[i] = sum(b)
	}
	mustOK(t, s.save(m))
	mustOK(t, os.WriteFile(name, next[0], 0600))
	mustOK(t, s.sync(first))
	checkListening(t, out, first)
	mustOK(t, s.sync(next))
	checkListening(t, out, next)
	mustOK(t, s.sync(listeningImages{}))
	checkListening(t, out, orig)
	m, e = s.state()
	mustOK(t, e)
	expect(t, m.Current == m.Stock && m.Pending == (listeningHashes{}))
}

func TestListeningLocalFileLimit(t *testing.T) {
	s, out, orig := listeningFixture(t)
	expect(t, len(orig[2]) > led.MaxBytes)
	mustOK(t, s.sync(listeningImages{}))
	img, err := renderListening(testProgram(t).Clips["listening"], 24)
	mustOK(t, err)
	img[2] = make([]byte, maxListeningGIF+1)
	expect(t, s.sync(img) != nil)
	checkListening(t, out, orig)
}

func TestListeningNoForeignWrites(t *testing.T) {
	img, e := renderListening(testProgram(t).Clips["listening"], 90)
	mustOK(t, e)
	for _, tc := range []string{"firmware", "backup", "mode", "symlink", "link", "dir", "label", "journal", "write"} {
		t.Run(tc, func(t *testing.T) {
			s, out, orig := listeningFixture(t)
			last := listeningParts[2].name
			name := out + "/" + last
			switch tc {
			case "firmware":
				orig[2] = []byte("new firmware")
				mustOK(t, os.WriteFile(name, orig[2], 0600))
			case "backup":
				mustOK(t, os.WriteFile(s.dir+"/"+last, []byte("unknown"), 0600))
			case "mode":
				mustOK(t, os.Chmod(name, 0644))
			case "symlink":
				mustOK(t, os.Remove(name))
				mustOK(t, os.Symlink(s.dir+"/"+last, name))
			case "link":
				mustOK(t, os.Link(name, s.dir+"/other"))
			case "dir":
				mustOK(t, os.Rename(out, out+".old"))
				mustOK(t, os.Symlink(out+".old", out))
			case "label":
				s.label = func(*os.File, string, bool) error { return errPerm }
			case "journal":
				mustOK(t, os.Chmod(s.dir+"/state.json", 0644))
			case "write":
				writes := 0
				s.label = func(_ *os.File, _ string, set bool) error {
					if set {
						writes++
						if writes == 2 {
							return errPerm
						}
					}
					return nil
				}
			}
			expect(t, s.sync(img) != nil)
			checkListening(t, out, orig)
		})
	}
}

func TestListeningWorkerRestartAndStop(t *testing.T) {
	store, out, orig := listeningFixture(t)
	dir := filepath.Dir(store.dir)
	p := testProgram(t)
	p.Dial.Screen.Schedule.Enabled = false
	mustOK(t, atomicFile(dir+"/studio-clock.json", packedCompact(p)))
	s := newStudioOutput(dir, nil)
	s.listening = &listeningSync{store: store, wake: make(chan struct{}, 1)}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); s.maintainListening(ctx) }()
	defer func() { cancel(); <-done }()
	wait := func(status string) {
		t.Helper()
		for end := time.Now().Add(3 * time.Second); time.Now().Before(end); {
			s.mu.Lock()
			v := s.listening.status
			s.mu.Unlock()
			if v == status {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatal("waiting for", status)
	}
	wait("ready")
	first, err := renderListening(p.Clips["listening"], 90)
	mustOK(t, err)
	checkListening(t, out, first)
	for i, id := range []string{"jc-sora", "jc-drake", "jc-arcade", "jc-cats"} {
		v := testProgram(t)
		v.Theme = id
		v.Dial.Screen.Schedule.Enabled = false
		v.Dial.Screen.Brightness = 40 + i
		v.Clips["listening"] = v.Clips[[]string{"idle", "music", "thinking", "speaking"}[i]]
		s.mu.Lock()
		s.clock = v.loop()
		s.notifyListening()
		s.mu.Unlock()
		if i == 3 {
			wait("ready")
			wanted, err := renderListening(v.Clips["listening"], 43)
			mustOK(t, err)
			checkListening(t, out, wanted)
		}
	}
	s.mu.Lock()
	ok := s.clearDial()
	s.mu.Unlock()
	expect(t, ok)
	wait("stock")
	checkListening(t, out, orig)
	expect(t, newStudioOutput(dir, nil).clock == nil)
}
