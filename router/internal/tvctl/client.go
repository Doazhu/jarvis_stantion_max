// Package tvctl talks to one short-lived Android MediaController child over
// private pipes. Only the VM is reused. Each operation takes a fresh session list.
package tvctl

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
)

var path = "/data/local/jarvis-media/control-pipe.jar"

const expected = "65d40e9ced80b8af61a10f39863ac21d742a20043851f9c5af8047c1f4650f2d"
const header = "JCTRL1 "
const idle = 90 * time.Second

type Status int

const (
	Failed     Status = iota // never retry an operation with unknown delivery
	NotStarted               // only safe point at which to use the previous implementation
	Rejected
	Sent
	Checked
)

type Result struct {
	Status Status
	Probe  string
	PID    int
}

type Client struct {
	mu     sync.Mutex
	newCmd func() (*exec.Cmd, error)
	ttl    time.Duration
	child  *session
	timer  *time.Timer
	tick   uint64
}

type session struct {
	cmd     *exec.Cmd
	input   io.WriteCloser
	lines   chan string
	closing chan struct{}
	exited  chan struct{}
}

func New() *Client { return &Client{newCmd: android, ttl: idle} }

func android() (*exec.Cmd, error) {
	if !filepath.IsAbs(path) || strings.Contains(path, "..") {
		return nil, errors.New("invalid helper file")
	}
	// The JAR is accessible only in a root-owned, private directory. Do not
	// execute arbitrary contents from a configuration value or from the request.
	for _, name := range []string{filepath.Dir(path), path} {
		f, err := os.Lstat(name)
		if err != nil {
			return nil, err
		}
		wantDir := name != path
		if f.Sys().(*syscall.Stat_t).Uid != 0 || f.Mode().Perm()&0077 != 0 ||
			(wantDir && !f.IsDir()) || (!wantDir && (!f.Mode().IsRegular() || f.Size() > 65536 || f.Mode().Perm() != 0400)) {
			return nil, errors.New("invalid helper file")
		}
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	h := sha256.Sum256(b)
	if hex.EncodeToString(h[:]) != expected {
		return nil, errors.New("invalid helper digest")
	}
	cmd := exec.Command("/system/bin/app_process", "/system/bin", "local.jarvis.Control", "pipe")
	cmd.Env = []string{"PATH=/system/bin:/vendor/bin", "ANDROID_ROOT=/system", "ANDROID_DATA=/data", "CLASSPATH=" + path}
	return cmd, nil
}

func (c *Client) start() (*session, error) {
	cmd, err := c.newCmd()
	if err != nil {
		return nil, err
	}
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		in.Close()
		return nil, err
	}
	if err = cmd.Start(); err != nil {
		in.Close()
		out.Close()
		return nil, err
	}
	p := &session{cmd, in, make(chan string, 1), make(chan struct{}), make(chan struct{})}
	go func() {
		sc := bufio.NewScanner(out)
		sc.Buffer(make([]byte, 512), 1024)
		for sc.Scan() {
			s, ok := strings.CutPrefix(sc.Text(), header)
			if !ok {
				continue
			}
			select {
			case p.lines <- s:
			case <-p.closing:
			}
		}
		if sc.Err() != nil {
			_ = cmd.Process.Kill()
		}
		close(p.lines)
		_ = cmd.Wait()
		close(p.exited)
	}()
	return p, nil
}
func (c *Client) drop() {
	c.tick++
	if c.timer != nil {
		c.timer.Stop()
		c.timer = nil
	}
	if p := c.child; p != nil {
		c.child = nil
		close(p.closing)
		_ = p.input.Close() // EOF normally ends the child immediately
		select {
		case <-p.exited:
		case <-time.After(300 * time.Millisecond):
			_ = p.cmd.Process.Kill()
			<-p.exited
		}
	}
}
func (c *Client) Close() { c.mu.Lock(); defer c.mu.Unlock(); c.drop() }
func (c *Client) arm() {
	c.tick++
	stamp := c.tick
	if c.timer != nil {
		c.timer.Stop()
	}
	c.timer = time.AfterFunc(c.ttl, func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		if stamp == c.tick {
			c.drop()
		}
	})
}
func receive(ctx context.Context, p *session) string {
	select {
	case <-ctx.Done():
		return ""
	case s := <-p.lines:
		return s
	}
}
func (c *Client) ensure(ctx context.Context) bool {
	if c.child != nil {
		select {
		case <-c.child.exited:
			c.drop()
		default:
			return true
		}
	}
	p, e := c.start()
	if e != nil {
		return false
	}
	c.child = p
	limited, cancel := context.WithTimeout(ctx, 2400*time.Millisecond)
	defer cancel()
	if receive(limited, p) != "READY" {
		c.drop()
		return false
	}
	return true
}

// Warm only prepares a VM. There is no media operation or persisted session.
func (c *Client) Warm() {
	if !c.mu.TryLock() {
		return
	}
	defer c.mu.Unlock()
	if c.ensure(context.Background()) {
		c.arm()
	}
}
func (c *Client) Do(ctx context.Context, action string) Result {
	switch action {
	case "probe", "next", "previous", "pause":
	default:
		return Result{Status: Rejected}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if ctx.Err() != nil {
		return Result{Status: Failed}
	}
	if !c.ensure(ctx) {
		return Result{Status: NotStarted}
	}
	p := c.child
	if ctx.Err() != nil {
		c.drop()
		return Result{Status: Failed}
	}
	// At most one short, whitelisted line can be in flight.
	if _, e := io.WriteString(p.input, action+"\n"); e != nil {
		c.drop()
		return Result{Status: Failed}
	}
	limited, cancel := context.WithTimeout(ctx, 1600*time.Millisecond)
	defer cancel()
	reply := receive(limited, p)
	r := Result{PID: p.cmd.Process.Pid}
	switch {
	case reply == "REJECT":
		r.Status = Rejected
	case reply == "SENT" && action != "probe":
		r.Status = Sent
	case action == "probe" && strings.HasPrefix(reply, "PROBE unique=1 tag=spotify-android-tv-media-session package=com.spotify.tv.android "):
		r.Status = Checked
		r.Probe = reply
	default:
		c.drop()
		return Result{Status: Failed}
	}
	c.arm()
	return r
}
