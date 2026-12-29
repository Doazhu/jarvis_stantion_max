package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"io"
	"math"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func digestChecked(path string) string {
	f, e := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if e != nil {
		return ""
	}
	defer f.Close()
	i, e := f.Stat()
	if e != nil || !owned(i) || !i.Mode().IsRegular() || i.Mode().Perm()&0022 != 0 || i.Size() > 64<<20 || i.Sys().(*syscall.Stat_t).Nlink != 1 {
		return ""
	}
	h := sha256.New()
	if _, e = io.Copy(h, f); e != nil {
		return ""
	}
	return hex.EncodeToString(h.Sum(nil))
}
func num(s string) int { n, _ := strconv.Atoi(strings.TrimSpace(s)); return n }
func small(p string) []byte {
	f, e := os.Open(p)
	if e != nil {
		return nil
	}
	defer f.Close()
	b, _ := io.ReadAll(io.LimitReader(f, 64000))
	return b
}
func pfile(pid int, n string) string { return "/proc/" + strconv.Itoa(pid) + "/" + n }
func cmdline(p int) []byte           { return small(pfile(p, "cmdline")) }
func sameExe(p procEntry, path string) bool {
	if p.pid < 2 {
		return false
	}
	s, _ := os.Readlink(pfile(p.pid, "exe"))
	return s == path && procInfo(p.pid).start == p.start
}

type procEntry struct{ pid, start, rss, ticks int }

func procInfo(pid int) procEntry {
	if pid < 2 {
		return procEntry{}
	}
	s := string(small(pfile(pid, "stat")))
	i := strings.LastIndex(s, ") ")
	if i < 0 {
		return procEntry{}
	}
	f := strings.Fields(s[i+2:])
	if len(f) < 22 || f[0] == "Z" || num(f[19]) <= 0 {
		return procEntry{}
	}
	return procEntry{pid, num(f[19]), num(f[21]) * os.Getpagesize() / 1024, num(f[11]) + num(f[12])}
}
func procList() []int {
	e, _ := os.ReadDir("/proc")
	p := []int{}
	for _, v := range e {
		if k := num(v.Name()); k > 1 {
			p = append(p, k)
		}
	}
	return p
}
func oneProcess(name string) procEntry {
	var v procEntry
	for _, k := range procList() {
		if strings.TrimSpace(string(small(pfile(k, "comm")))) == name {
			p := procInfo(k)
			if p.pid == 0 {
				continue
			}
			if v.pid > 0 {
				return procEntry{}
			}
			v = p
		}
	}
	return v
}
func watchOK() bool {
	for _, k := range procList() {
		if strings.TrimSpace(string(small(pfile(k, "comm")))) != "jarvis-watch.sh" {
			continue
		}
		p := "/data/local/tmp/jarvis-watch.sh"
		if bytes.Contains(cmdline(k), []byte(p+"\x00")) && hashOK(p, "432416dd6465702e5cd3fe0bde823541e32e7652e61e2b453ef0580cdd0c40f6") {
			return true
		}
	}
	return false
}
func uptime() int     { a, _, _ := strings.Cut(string(small("/proc/uptime")), "."); return num(a) }
func clockNow() int64 { return time.Now().Unix() }
func service(p procEntry, up int, code int, ms ...int) object {
	alive := p.pid > 0 && (code == -1 || code == 200 || code == 302)
	span := 0
	if p.pid > 0 {
		span = max(0, up-p.start/100)
	}
	v := object{"pid": p.pid, "rss": p.rss, "uptime": span, "http": max(0, code), "ok": alive}
	if len(ms) == 1 && code > 0 {
		v["ms"] = ms[0]
	}
	return v
}

type cpuMeter struct {
	all, idle uint64
	last      time.Time
}

func (c *cpuMeter) load() any {
	line, _, _ := strings.Cut(string(small("/proc/stat")), "\n")
	a := strings.Fields(line)
	if len(a) < 6 || a[0] != "cpu" {
		return nil
	}
	var total, idle uint64
	for i := 1; i < min(len(a), 9); i++ {
		v, _ := strconv.ParseUint(a[i], 10, 64)
		total += v
		if i == 4 || i == 5 {
			idle += v
		}
	}
	var out any
	if c.all > 0 && total > c.all && idle >= c.idle && total-c.all >= idle-c.idle {
		out = math.Round(1000*(1-float64(idle-c.idle)/float64(total-c.all))) / 10
	}
	c.all, c.idle = total, idle
	c.last = time.Now()
	return out
}
func (n *Node) host(up int) object {
	m := object{"cpu": n.sampler.load(), "uptime": up}
	keys := map[string]string{"MemAvailable:": "mem", "MemTotal:": "total", "SwapFree:": "swap", "SwapTotal:": "swapTotal"}
	for _, l := range strings.Split(string(small("/proc/meminfo")), "\n") {
		v := strings.Fields(l)
		if len(v) < 2 {
			continue
		}
		if k := keys[v[0]]; k != "" {
			m[k] = num(v[1])
		}
	}
	var st syscall.Statfs_t
	if syscall.Statfs(n.dir, &st) == nil {
		m["disk"] = int64(st.Bavail) * int64(st.Bsize) / (1 << 20)
		m["diskTotal"] = int64(st.Blocks) * int64(st.Bsize) / (1 << 20)
	}
	t := num(string(small("/sys/class/thermal/thermal_zone0/temp")))
	if t > 1000 && t < 130000 {
		m["temp"] = float64(t) / 1000
	} else if n.role == "hub" {
		if v := num(string(small("/sys/class/power_supply/battery/temp"))); v > 0 && v < 800 {
			m["temp"] = float64(v) / 10
			m["battery"] = true
		}
	}
	if x, _, ok := strings.Cut(string(small("/proc/loadavg")), " "); ok {
		if f, e := strconv.ParseFloat(x, 64); e == nil {
			m["load"] = f
		}
	}
	return m
}
func processMap(names []string, hub bool) map[string]procEntry {
	found := map[string]procEntry{}
	watch := map[string]bool{}
	for _, k := range names {
		watch[k] = true
	}
	for _, pid := range procList() {
		c := strings.TrimSpace(string(small(pfile(pid, "comm"))))
		if !watch[c] {
			continue
		}
		if !hub {
			found[c] = procInfo(pid)
			continue
		}
		b := cmdline(pid)
		switch {
		case c == "ssh" && bytes.Contains(b, []byte("127.0.0.1:18090:127.0.0.1:8090\x00")):
			found["haSSH"] = procInfo(pid)
		case c == "ssh" && bytes.Contains(b, []byte("127.0.0.1:18095:127.0.0.1:18095\x00")):
			found["ttsSSH"] = procInfo(pid)
		case c == "ssh" && bytes.Contains(b, []byte(adbForward+"\x00")):
			found["controlSSH"] = procInfo(pid)
		case bytes.Contains(b, []byte("\x00homeassistant\x00")):
			found["ha"] = procInfo(pid)
		case bytes.Contains(b, []byte("voice-worker.py")):
			found["vosk"] = procInfo(pid)
		}
	}
	return found
}
func (n *Node) edge() object {
	up := uptime()
	p := processMap([]string{"python3", "python", "ssh", "python3.12", "python3.13", "python3.14", "python3.11"}, true)
	var ids struct{ HTTP, Worker int }
	if b, e := safeRead(piperDir+"/run/ids.json", 512, 0600); e == nil {
		_ = json.Unmarshal(b, &ids)
	}
	for k, a := range map[string]int{"piper": ids.Worker, "http": ids.HTTP} {
		if a > 1 {
			p[k] = procInfo(a)
		}
	}
	hc, hm := timed(8123, "/", nil)
	rc, rm := timed(18090, "/healthz", nil)
	vc, vm := timed(18095, "/healthz", nil)
	x := n.host(up)
	x["services"] = object{"ha": service(p["ha"], up, hc, hm), "haSSH": service(p["haSSH"], up, rc, rm), "piper": service(p["piper"], up, vc, vm), "http": service(p["http"], up, vc, vm), "ttsSSH": service(p["ttsSSH"], up, -1), "panel": service(procInfo(os.Getpid()), up, -1), "link": service(p["controlSSH"], up, -1)}
	x["vosk"] = p["vosk"].pid
	x["rtf"] = lastRTF()
	if b, e := n.store.read("voice"); e == nil {
		var v Voice
		if json.Unmarshal(b.Public, &v) == nil {
			x["voice"] = v.Voice
		}
	}
	return x
}

type mediaMeter struct {
	when       time.Time
	state, vol int
	mute       bool
	device     bool
}

var mediaRx = regexp.MustCompile(`state=PlaybackState \{state=([0-9]+)`)
var speakerRx = regexp.MustCompile(`2 \(speaker\): ([0-9]{1,3})`)

func dumpsys(which string) []byte {
	if which != "audio" && which != "media_session" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 1450*time.Millisecond)
	defer cancel()
	c := exec.CommandContext(ctx, "/system/bin/dumpsys", which)
	c.Env = envStation()
	out, e := c.StdoutPipe()
	if e != nil || c.Start() != nil {
		return nil
	}
	b, _ := io.ReadAll(io.LimitReader(out, 240<<10))
	out.Close()
	_ = c.Wait()
	return b
}
func mediaState() int {
	data := dumpsys("media_session")
	if len(data) == 0 {
		return -1
	}
	const pat = "package=com.spotify.tv.android"
	_, s, ok := strings.Cut(string(data), pat)
	if !ok {
		return 0
	}
	if v, _, found := strings.Cut(s, "\n    package="); found {
		s = v
	}
	if a := mediaRx.FindStringSubmatch(s[:min(len(s), 1780)]); len(a) == 2 {
		return num(a[1])
	}
	return -1
}
func (m *mediaMeter) get() object {
	if time.Since(m.when) > 14*time.Second {
		m.state = mediaState()
		m.vol = -1
		m.device = false
		_, a, ok := strings.Cut(string(dumpsys("audio")), "- STREAM_MUSIC:")
		if ok {
			a, _, _ = strings.Cut(a, "\n- STREAM_")
			if v := speakerRx.FindStringSubmatch(a); len(v) == 2 && num(v[1]) <= 100 {
				m.vol = num(v[1])
			}
			m.mute = strings.Contains(a, "Muted: true")
			m.device = strings.Contains(a, "Devices: speaker")
		}
		m.when = time.Now()
	}
	return object{"state": m.state, "volume": m.vol, "mute": m.mute, "speaker": m.device}
}
func (n *Node) station() object {
	p := processMap([]string{"quasar-bridge", "jarvis-router", "wakeword"}, false)
	up := uptime()
	x := n.host(up)
	h, bm, ok := liveTimed()
	var w struct {
		Audio struct{ OK bool }
		Words []struct {
			Name    string
			Enabled bool
			Takes   int
			Actions []string
		}
	}
	wc, wm := timed(8780, "/api/state", &w)
	rc, rm := timed(8090, "/healthz", nil)
	bc := 0
	if ok {
		bc = 200
		x["bridge"] = h
	}
	healthy := false
	for _, k := range w.Words {
		if k.Name == "Джарвис" {
			x["takes"] = k.Takes
			healthy = w.Audio.OK && k.Takes == 55 && k.Enabled && len(k.Actions) == 1 && k.Actions[0] == "alice"
		}
	}
	if !healthy {
		wc = 0
	}
	x["mic"] = healthy
	x["services"] = object{"bridge": service(p["quasar-bridge"], up, bc, bm), "router": service(p["jarvis-router"], up, rc, rm), "wake": service(p["wakeword"], up, wc, wm), "agent": service(procInfo(os.Getpid()), up, -1)}
	x["audio"] = n.media.get()
	x["piperHTTP"] = get(18095, "/healthz", nil)
	if info, e := private("meta", nil); e == nil {
		x["meta"] = info
	}
	if ca, e := safeRead(jarDir+"/certs/russian_trusted_root_ca.pem", 32768, 0600); e == nil {
		if p, _ := pem.Decode(ca); p != nil {
			x["ca"] = sum(p.Bytes) == "d26d2d0231b7c39f92cc738512ba54103519e4405d68b5bd703e9788ca8ecf31"
		}
	}
	n.panelInputs(x)
	x["testProfile"] = sameExe(p["quasar-bridge"], qbDir+"/quasar-bridge")
	return x
}
func tailLines(path string, lim int64, process func([]byte)) {
	f, e := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if e != nil {
		return
	}
	defer f.Close()
	i, e := f.Stat()
	if e != nil || !i.Mode().IsRegular() || !owned(i) || i.Mode().Perm()&0077 != 0 || i.Sys().(*syscall.Stat_t).Nlink != 1 {
		return
	}
	if i.Size() > lim {
		if _, e = f.Seek(-lim, io.SeekEnd); e != nil {
			return
		}
	}
	s := bufio.NewScanner(io.LimitReader(f, lim))
	if i.Size() > lim {
		s.Scan()
	}
	for s.Scan() {
		process(s.Bytes())
	}
}
func lastRTF() any {
	var r any
	tailLines(piperDir+"/run/events.jsonl", 8192, func(b []byte) {
		var v struct {
			RTF    float64
			Reason string
			Bytes  int
		}
		if json.Unmarshal(b, &v) == nil && v.Bytes > 0 && v.RTF > 0 && v.RTF <= 40 {
			r = v.RTF
		}
	})
	return r
}
