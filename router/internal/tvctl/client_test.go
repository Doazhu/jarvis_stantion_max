package tvctl

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// This child is a protocol double. It can neither load Android classes nor play audio.
func TestChild(t *testing.T) {
	mode := os.Getenv("TVCTL_TEST_CHILD")
	if mode == "" {
		return
	}
	if mode == "unavailable" {
		fmt.Println("JCTRL1 UNAVAILABLE")
		return
	}
	fmt.Println("JCTRL1 READY")
	sc := bufio.NewScanner(os.Stdin)
	for sc.Scan() {
		f, e := os.OpenFile(os.Getenv("TVCTL_TEST_LOG"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
		if e != nil {
			os.Exit(90)
		}
		fmt.Fprintln(f, sc.Text())
		f.Close()
		switch mode {
		case "die":
			os.Exit(8)
		case "timeout":
			select {
			case <-time.After(4 * time.Second):
				return
			}
		case "uncertain":
			fmt.Println("JCTRL1 UNCERTAIN")
		case "dup":
			fmt.Println("JCTRL1 REJECT")
		case "garbled":
			fmt.Println("JCTRL1 SENTX")
		default:
			if sc.Text() == "probe" {
				fmt.Println("JCTRL1 PROBE unique=1 tag=spotify-android-tv-media-session package=com.spotify.tv.android state=2")
			} else {
				fmt.Println("JCTRL1 SENT")
			}
		}
	}
}
func double(t *testing.T, mode string) (*Client, string, *atomic.Int32) {
	t.Helper()
	n := new(atomic.Int32)
	file := filepath.Join(t.TempDir(), "events")
	c := &Client{ttl: time.Minute, newCmd: func() (*exec.Cmd, error) {
		n.Add(1)
		if mode == "missing" {
			return nil, errors.New("missing")
		}
		cmd := exec.Command(os.Args[0], "-test.run=^TestChild$")
		cmd.Env = []string{"TVCTL_TEST_CHILD=" + mode, "TVCTL_TEST_LOG=" + file, "GORACE=atexit_sleep_ms=0"}
		return cmd, nil
	}}
	t.Cleanup(c.Close)
	return c, file, n
}
func TestDelivery(t *testing.T) {
	for _, r := range []struct {
		name   string
		status Status
		sent   int
	}{
		{"die", Failed, 1}, {"uncertain", Failed, 1}, {"dup", Rejected, 1}, {"garbled", Failed, 1},
		{"ok", Sent, 1}, {"unavailable", NotStarted, 0}, {"missing", NotStarted, 0}, {"timeout", Failed, 1},
	} {
		t.Run(r.name, func(t *testing.T) {
			c, path, n := double(t, r.name)
			res := c.Do(context.Background(), "next")
			c.Close()
			if res.Status != r.status {
				t.Fatalf("status %d", res.Status)
			}
			log, _ := os.ReadFile(path)
			if int(n.Load()) != 1 || strings.Count(string(log), "next\n") != r.sent {
				t.Fatal("delivery count")
			}
		})
	}
}
func TestIdleAndGoroutines(t *testing.T) {
	c, file, n := double(t, "ok")
	base := runtime.NumGoroutine()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if c.Do(ctx, "pause").Status != Failed || c.Do(context.Background(), "play").Status != Rejected || n.Load() != 0 {
		t.Fatal("unsafe start")
	}
	c.Warm()
	const count = 240
	var wg sync.WaitGroup
	for i := range count {
		wg.Add(1)
		go func() {
			defer wg.Done()
			x := c.Do(context.Background(), []string{"pause", "next", "previous"}[i%3])
			if x.Status != Sent {
				t.Error("wrong protocol result")
			}
		}()
	}
	wg.Wait()
	c.mu.Lock()
	c.ttl = 40 * time.Millisecond
	c.mu.Unlock()
	if c.Do(context.Background(), "probe").Status != Checked {
		t.Fatal("unverified")
	}
	c.mu.Lock()
	p := c.child
	c.mu.Unlock()
	if p == nil {
		t.Fatal("child absent")
	}
	select {
	case <-p.exited:
	case <-time.After(2 * time.Second):
		t.Fatal("idle did not exit")
	}
	c.Close()
	b, _ := os.ReadFile(file)
	if int(n.Load()) != 1 || strings.Count(string(b), "\n") != count+1 || strings.Count(string(b), "pause\n") != 80 {
		t.Fatal("duplicate or lost")
	}
	for range 4 {
		c.Warm()
		c.Close()
	}
	runtime.GC()
	got := runtime.NumGoroutine()
	if got > base+1 {
		t.Fatalf("goroutines grew: %d -> %d", base, got)
	}
	t.Logf("serialized=%d single_child=true idle_exit=true goroutines_before=%d after=%d", count, base, got)
}
