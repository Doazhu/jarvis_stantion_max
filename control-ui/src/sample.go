package main

import (
	"bytes"
	"encoding/json"
	"io"
	"math"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

const (
	logChunk = 256 << 10
	logProof = 1024
	logLine  = 4096
)

var bridgeLogs = []string{"/bridge-test.log", "/bridge.log"}
var logRotated = []string{".previous", ".1"}
var stationServices = map[string]string{"bridge": "quasar-bridge", "router": "jarvis-router"}

type voiceEvent struct {
	At       int64  `json:"t"`
	Piper    int    `json:"p"`
	Encode   int    `json:"e"`
	First    int    `json:"f"`
	Fallback bool   `json:"b"`
	Reason   string `json:"r"`
}
type stationSample struct {
	Host   json.RawMessage `json:"host"`
	RSS    map[string]int  `json:"rss"`
	Voice  []voiceEvent    `json:"voice"`
	Cursor logCursor       `json:"cursor"`
	More   bool            `json:"more"`
}
type logCursor struct {
	Inode uint64 `json:"ino"`
	Pos   int64  `json:"pos"`
	Mark  string `json:"mark"`
}
type logFile struct {
	f     *os.File
	inode uint64
	size  int64
}

func spentMS(v *float64) int {
	if v == nil || *v <= 0 || *v > 600000 {
		return -1
	}
	return max(1, int(math.Round(*v)))
}
func speechLine(line []byte) (voiceEvent, bool) {
	line = bytes.TrimLeft(line, "\x00")
	if len(line) > logLine || !bytes.Contains(line, []byte(`"msg":"external_tts"`)) {
		return voiceEvent{}, false
	}
	var v struct {
		Time        time.Time
		TTS, Reason string
		Chunks      int
		Piper       *float64 `json:"piper_ms"`
		Encode      *float64 `json:"opus_encode_ms"`
		First       *float64 `json:"first_audio_ms"`
	}
	if json.Unmarshal(line, &v) != nil || v.Time.Unix() <= 0 {
		return voiceEvent{}, false
	}
	switch v.TTS {
	case "piper", "yandex_fallback":
	case "alice_original":
		if v.Chunks <= 0 && v.Reason != "timeout" {
			return voiceEvent{}, false
		}
	default:
		return voiceEvent{}, false
	}
	return voiceEvent{v.Time.Unix(), spentMS(v.Piper), spentMS(v.Encode), spentMS(v.First), v.TTS != "piper", voiceReasons[reasonIndex(v.Reason)]}, true
}
func newest(paths []string) (string, int64) {
	best, size, at := paths[0], int64(0), time.Time{}
	for _, p := range paths {
		if f, i := openLog(p); f != nil {
			f.Close()
			if i.ModTime().After(at) {
				best, size, at = p, i.Size(), i.ModTime()
			}
		}
	}
	return best, size
}
func withDir(dir string, names []string) []string {
	out := make([]string, len(names))
	for i, v := range names {
		out[i] = dir + v
	}
	return out
}
func bridgeLog() string {
	p, _ := newest(withDir(qbDir, bridgeLogs))
	return p
}
func tailBridge(lim int64, process func([]byte)) {
	p, size := newest(withDir(qbDir, bridgeLogs))
	if size < lim {
		old, _ := newest(withDir(p, logRotated))
		tailLines(old, lim-size, process)
	}
	tailLines(p, lim, process)
}
func newLogFile(path string) *logFile {
	f, i := openLog(path)
	if f == nil {
		return nil
	}
	return &logFile{f, i.Sys().(*syscall.Stat_t).Ino, i.Size()}
}
func (l *logFile) close() {
	if l != nil {
		l.f.Close()
	}
}
func (l *logFile) at(pos int64) logCursor {
	b := make([]byte, min(pos, logProof))
	if _, e := l.f.ReadAt(b, pos-int64(len(b))); e != nil {
		b = nil
	}
	return logCursor{l.inode, pos, sum(b)[:32]}
}
func (l *logFile) fits(c logCursor) bool {
	if l == nil || c.Pos < 0 || l.size < c.Pos {
		return false
	}
	if c.Pos == 0 {
		return l.inode == c.Inode
	}
	return l.at(c.Pos).Mark == c.Mark
}
func (l *logFile) end() logCursor {
	b := make([]byte, min(l.size, logLine))
	if _, e := l.f.ReadAt(b, l.size-int64(len(b))); e != nil {
		return l.at(l.size)
	}
	if i := bytes.LastIndexByte(b, '\n'); i >= 0 {
		return l.at(l.size - int64(len(b)-i-1))
	}
	if int64(len(b)) == l.size {
		return l.at(0)
	}
	return l.at(l.size)
}
func (l *logFile) read(c logCursor, process func([]byte)) (logCursor, bool) {
	b := make([]byte, min(l.size-c.Pos, logChunk))
	n, e := l.f.ReadAt(b, c.Pos)
	if e != nil && e != io.EOF {
		return c, false
	}
	b = b[:n]
	used := bytes.LastIndexByte(b, '\n') + 1
	for line := range bytes.Lines(b[:used]) {
		process(line)
	}
	if used == 0 && n == logChunk {
		used = n
	}
	return l.at(c.Pos + int64(used)), n == logChunk && c.Pos+int64(n) < l.size
}
func follow(path string, c logCursor, process func([]byte)) (logCursor, bool) {
	now := newLogFile(path)
	defer now.close()
	fresh := logCursor{Mark: sum(nil)[:32]}
	if c.Mark == "" {
		if now == nil {
			return fresh, false
		}
		return now.end(), false
	}
	if now != nil {
		fresh.Inode = now.inode
	}
	if now.fits(c) {
		return now.read(c, process)
	}
	for _, ext := range logRotated {
		old := newLogFile(path + ext)
		if !old.fits(c) {
			old.close()
			continue
		}
		defer old.close()
		next, more := old.read(c, process)
		if more || now == nil {
			return next, more
		}
		return fresh, true
	}
	if now == nil {
		return c, false
	}
	for _, name := range bridgeLogs {
		other := filepath.Dir(path) + name
		if other == path {
			continue
		}
		for _, p := range append([]string{other}, withDir(other, logRotated)...) {
			old := newLogFile(p)
			if !old.fits(c) {
				old.close()
				continue
			}
			defer old.close()
			if next, more := old.read(c, process); more {
				return next, true
			}
			return now.end(), false
		}
	}
	return now.read(fresh, process)
}
func (n *Node) tracked() map[string]int {
	names := []string{}
	stale := false
	out := map[string]int{}
	for id, name := range stationServices {
		names = append(names, name)
		p, was := n.procs[name], procEntry{}
		if p.pid > 0 {
			was = procInfo(p.pid)
		}
		if was.pid == 0 || was.start != p.start {
			stale = true
		}
		out[id] = was.rss
	}
	if stale {
		n.procs = processMap(names, false)
		for id, name := range stationServices {
			out[id] = n.procs[name].rss
		}
	}
	return out
}
func (n *Node) hostSample() json.RawMessage {
	m := n.host(uptime())
	m["cpu"] = n.meter.rates(historyStep * time.Second).cpu
	b, _ := json.Marshal(m)
	return b
}
func (n *Node) sample(b []byte) Reply {
	var c logCursor
	if len(b) > 0 && !strict(b, &c) || len(c.Mark) > 32 || c.Pos < 0 {
		return outcome(errInvalid)
	}
	v := stationSample{Host: n.hostSample(), RSS: n.tracked(), Voice: []voiceEvent{}}
	v.Cursor, v.More = follow(bridgeLog(), c, func(line []byte) {
		if e, ok := speechLine(line); ok {
			v.Voice = append(v.Voice, e)
		}
	})
	if n.led != nil && len(v.Voice) > 0 {
		last := v.Voice[len(v.Voice)-1]
		if last.Fallback && time.Since(time.Unix(last.At, 0)).Abs() < 8*time.Second {
			n.led.mu.Lock()
			n.led.fallbackUntil = time.Unix(last.At, 0).Add(8 * time.Second)
			n.led.mu.Unlock()
		}
	}
	return done(v)
}
