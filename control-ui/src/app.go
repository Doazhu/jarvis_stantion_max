// Jarvis Control. Same executable for Termux and the fixed station worker.
// The station dials out over mTLS. It never binds an administration port.
package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	version       = "1.0"
	home          = "/data/data/com.termux/files/home"
	prefix        = "/data/data/com.termux/files/usr"
	jarDir        = "/data/jarvis"
	optDir        = "/data/local/jarvis-options"
	oldRouterHash = "bb8c56d1515cf090c52c7e574659370cd8d24d32f83924cd05f4fdd0c23834c2"
	webAddr       = "127.0.0.1:18181"
	wireAddr      = "127.0.0.1:18097"
	maxInput      = 224 << 10
)

var (
	piperDir       = home + "/.jarvis-piper"
	qbDir          = "/data/local/jarvis-bridge"
	qbHash         = "ed5341350f45cdac32ed38d13ba148ad73789ffcc3e4558d3e8cdf55cd2af243"
	previousBridge = ""
	approvedRouter = oldRouterHash
	previousRouter = ""
)
var packagedPlayer = ""
var errInvalid = errors.New("недопустимые данные")
var errData = errors.New("Неверный формат данных. Проверьте тип и список полей")
var errSnap = userError("Снимок не найден")
var errPerm = errors.New("Проверьте владельца, имя и права файла")
var errConflict = errors.New("Файл уже изменился. Обновите данные перед сохранением")
var errUnavailable = errors.New("Станция недоступна. Проверьте защищённое соединение")
var errLimits = errors.New("Операция не входит в разрешённый набор")
var errBusy = errors.New("Идёт другая операция. Подождите её завершения")

type Request struct {
	Op      string          `json:"op"`
	Item    string          `json:"item,omitempty"`
	Data    json.RawMessage `json:"data,omitempty"`
	Rev     string          `json:"rev,omitempty"`
	Confirm string          `json:"confirm,omitempty"`
}
type Reply struct {
	OK    bool            `json:"ok"`
	Error string          `json:"error,omitempty"`
	Data  json.RawMessage `json:"data,omitempty"`
	Audio []byte          `json:"audio,omitempty"`
}
type Invoke func(Request) Reply

// The Termux UID changes after every reinstall, so compare with the owner of its home.
func ownsHome(u int) bool {
	i, e := os.Stat(home)
	if e != nil {
		return false
	}
	s, ok := i.Sys().(*syscall.Stat_t)
	return ok && int(s.Uid) == u
}

func done(v any) Reply {
	b, e := json.Marshal(v)
	if e != nil {
		return fail("Не удалось собрать ответ")
	}
	return Reply{OK: true, Data: b}
}
func fail(s string) Reply { return Reply{Error: s} }
func outcome(e error) Reply {
	if e == nil {
		return done(map[string]bool{"confirmed": true})
	}
	var pe *os.PathError
	if errors.As(e, &pe) {
		return fail("Не удалось безопасно прочитать или записать файл")
	}
	var v userError
	if errors.As(e, &v) || e == errInvalid || e == errData || e == errPerm || e == errConflict || e == errUnavailable || e == errLimits || e == errBusy {
		return fail(e.Error())
	}
	return fail("Проверка операции не прошла")
}

type userError string

func (e userError) Error() string { return string(e) }
func opaque(fn func() Reply) (r Reply) {
	defer func() {
		if recover() != nil {
			r = fail("Действие прервано")
		}
	}()
	return fn()
}
func strict(b []byte, v any) bool {
	if len(b) == 0 || len(b) > maxInput || !jsontext.Value(b).IsValid() || bytes.Equal(bytes.TrimSpace(b), []byte("null")) {
		return false
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if d.Decode(v) != nil {
		return false
	}
	return true
}
func readLimit(r io.Reader, n int) ([]byte, error) {
	b, e := io.ReadAll(io.LimitReader(r, int64(n)+1))
	if len(b) > n {
		return nil, errInvalid
	}
	return b, e
}
func sum(b []byte) string    { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }
func equal(a, b string) bool { return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }
func entropy(n int) []byte {
	b := make([]byte, n)
	if _, e := rand.Read(b); e != nil {
		panic("entropy")
	}
	return b
}
func nonce() string { return hex.EncodeToString(entropy(32)) }
func privateDir(path string) bool {
	i, e := os.Lstat(path)
	return e == nil && i.IsDir() && i.Mode().Perm() == 0700 && owned(i)
}
func owned(i os.FileInfo) bool {
	st, ok := i.Sys().(*syscall.Stat_t)
	return ok && int(st.Uid) == os.Geteuid()
}
func pathOf() string {
	b, e := os.Executable()
	if e != nil {
		return ""
	}
	return filepath.Dir(b)
}
func must(ok bool) {
	if !ok {
		fmt.Fprintln(os.Stderr, "control: операция не выполнена")
		os.Exit(1)
	}
}
func lockAt(p string) (*os.File, error) {
	f, e := os.OpenFile(p, os.O_RDWR|os.O_CREATE|syscall.O_NOFOLLOW, 0600)
	if e != nil {
		return nil, errPerm
	}
	if syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil {
		f.Close()
		return nil, errBusy
	}
	return f, nil
}
func main() {
	syscall.Umask(0077)
	debug.SetMemoryLimit(15 << 20)
	defer func() {
		if recover() != nil {
			os.Exit(1)
		}
	}()
	d := pathOf()
	must(privateDir(d) && len(os.Args) == 2)
	op := os.Args[1]
	u := os.Geteuid()
	role := "hub"
	if u == 0 {
		role = "station"
	}
	must((role == "hub" && ownsHome(u) && filepath.Dir(d) == home && strings.HasPrefix(filepath.Base(d), ".jarvis-control.")) || (role == "station" && filepath.Dir(d) == "/data/local" && strings.HasPrefix(filepath.Base(d), "jarvis-control.")))
	switch op {
	case "identity":
		must(identity(d, role) == nil)
		return
	case "pair":
		must(pair(d, role) == nil)
		return
	case "passwd":
		must(role == "hub" && installPassword(d) == nil)
		return
	case "studio-probe":
		must(role == "station" && studioProbe(os.Stdin))
		return
	case "precheck":
		must(checkInstall(d, role) == nil)
		return
	case "serve":
	default:
		must(false)
	}
	lock, e := lockAt(d + "/instance.lock")
	must(e == nil)
	defer lock.Close()
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	conf, e := transportTLS(d, role)
	must(e == nil)
	info := procInfo(os.Getpid())
	must(info.pid > 0 && atomicFile(d+"/instance.pid", []byte(fmt.Sprintf("%d %d\n", info.pid, info.start))) == nil)
	node := newNode(d, role)
	go node.meter.run(ctx)
	if role == "station" {
		node.led = newStudioOutput(d, studioBridge)
		node.led.readFront = readFrontMask
		node.led.listening = newListening(d + "/listening")
		node.led.ring = newClockRing(d)
		var display sync.WaitGroup
		display.Go(func() { node.led.maintainListening(ctx) })
		display.Go(func() { node.led.monitorClockRing(ctx) })
		go node.led.recoverClock(ctx)
		stationLoop(ctx, conf, node.handle, node.led.disconnect)
		display.Wait()
		return
	}
	link := &Link{}
	must(link.listen(ctx, conf) == nil)
	node.remote = link.Call
	go serveClockWeather(ctx, d, node.remote)
	node.record(ctx)
	server := newWeb(d, webAddr, node.handle)
	// The SSH process is separate from HA and the voice tunnel. No global ports.
	must(serve(ctx, server, d) == nil)
}

type Node struct {
	dir, role string
	remote    Invoke
	store     *Store
	mu        sync.Mutex
	cache     map[string]cached
	meter     hostMeter
	past      *history
	media     mediaMeter
	probes    prober
	seen      stationView
	panel     panelMemory
	owner     cached
	procs     map[string]procEntry
	shown     screenMemory
	led       *studioOutput
	logAt     logCursor
}
type cached struct {
	until  time.Time
	result Reply
}

func newNode(d, role string) *Node {
	n := &Node{dir: d, role: role, cache: map[string]cached{}}
	n.store = production(d, role)
	if role == "hub" {
		n.past = newHistory()
		n.probes.tokens = d + "/node-tokens"
	}
	return n
}
func (n *Node) cached(key string, ttl time.Duration, compute func() Reply) Reply {
	if v := n.cache[key]; time.Now().Before(v.until) {
		return v.result
	}
	r := compute()
	if r.OK {
		n.cache[key] = cached{time.Now().Add(ttl), r}
	}
	return r
}
func (n *Node) call(q Request) Reply {
	if n.remote == nil {
		return outcome(errUnavailable)
	}
	return n.remote(q)
}
func (n *Node) handle(q Request) Reply {
	return opaque(func() Reply {
		if !allowed(q) || (q.Op == "sample" || q.Op == "clock-weather") && n.role == "hub" {
			return outcome(errLimits)
		}
		if q.Op == "metrics" && n.role == "hub" {
			return n.metrics(q.Item)
		}
		n.mu.Lock()
		defer n.mu.Unlock()
		if mutating(q.Op) {
			clear(n.cache)
		}
		if n.role == "hub" {
			switch q.Op {
			case "board":
				return n.board()
			case "nodes":
				return n.nodeList()
			case "display":
				return n.displayConfig()
			case "frame":
				return n.liveFrame()
			case "preview-state":
				return n.previewState(q.Data)
			case "studio-clock":
				if _, ok := parseDial(q.Data); !ok {
					return outcome(errData)
				}
				return n.call(q)
			case "studio-program":
				if parseProgram(q.Data) == nil {
					return outcome(errData)
				}
				return n.call(q)
			case "studio-auto":
				if parseTheme(q.Data) == nil {
					return outcome(errData)
				}
				return n.call(q)
			case "studio-show":
				if !validStudioClip(q.Data) {
					return outcome(errData)
				}
				return n.call(q)
			case "pack-check":
				return packCheck(q.Data)
			case "tools":
				return n.remoteTools()
			case "catalog":
				return n.allBackups()
			case "snap":
				return n.snapAll(q)
			case "piper-restart":
				return outcome(n.restartPiper())
			case "read", "save", "diff", "restore", "reset":
				if onHub(q.Item) {
					return n.manage(q)
				}
				if q.Item == "display" && mutating(q.Op) {
					r := n.call(q)
					n.keepPanel(r)
					return r
				}
			}
			return n.call(q)
		}
		switch q.Op {
		case "board":
			return n.cached("board", 2600*time.Millisecond, func() Reply { return done(n.station()) })
		case "read", "save", "diff", "restore", "reset":
			return n.manage(q)
		case "catalog":
			return n.localBackups()
		case "snap":
			return n.snapLocal()
		case "dry":
			return n.dry(q)
		case "events", "budget":
			return n.cached(q.Op, 3600*time.Millisecond, func() Reply { return n.journal(q.Op) })
		case "transport":
			n.media.when = time.Time{}
			return n.spotify(q)
		case "wav", "speaker":
			return n.speak(q)
		case "reload":
			return outcome(n.store.reloadNow())
		case "router-restart":
			return outcome(n.store.restartRouter())
		case "tools":
			return n.tools()
		case "sample":
			return n.sample(q.Data)
		case "forget":
			return n.forget(q)
		case "mode":
			return n.mode(q)
		case "volume":
			return routerVolume(http.MethodGet, nil)
		case "volume-set":
			return setVolume(q.Data)
		case "studio-status", "studio-show", "studio-auto", "studio-clock", "studio-program", "studio-stop", "clock-weather":
			return n.led.handle(q)
		}
		return outcome(errLimits)
	})
}
func onHub(k string) bool { return k == "voice" || k == "nodes" || k == "studio" || k == "addons" }
func mutating(op string) bool {
	switch op {
	case "studio-status", "board", "nodes", "metrics", "tools", "sample", "display", "frame", "preview-state", "read", "catalog", "diff", "dry", "events", "budget", "volume", "pack-check":
		return false
	}
	return true
}
func allowed(q Request) bool {
	if len(q.Item) > 70 || len(q.Rev) > 140 || len(q.Data) > maxInput || len(q.Confirm) > 80 {
		return false
	}
	if mutating(q.Op) && q.Confirm != q.Op {
		return false
	}
	switch q.Op {
	case "clock-weather":
		return q.Item == "" && q.Rev == "" && len(q.Data) <= 128
	case "studio-status", "studio-show", "studio-auto", "studio-clock", "studio-program", "studio-stop":
		return validStudioRequest(q)
	case "metrics":
		return (q.Item == "1h" || q.Item == "24h") && len(q.Data) == 0
	case "sample":
		return q.Item == "" && len(q.Data) <= 512
	case "volume-set":
		return q.Item == "" && len(q.Data) > 0 && len(q.Data) <= volumeInput
	case "pack-check":
		return q.Item == "" && len(q.Data) > 0
	case "volume", "board", "nodes", "tools", "display", "frame", "catalog", "snap", "events", "budget", "reload", "piper-restart", "router-restart", "forget":
		return q.Item == "" && len(q.Data) == 0
	case "read", "save", "restore", "diff":
		return resourceName(q.Item)
	case "reset":
		return q.Item == "display" && len(q.Data) == 0
	case "transport":
		_, ok := commands[q.Item]
		return ok && len(q.Data) == 0
	case "mode":
		return q.Item == "normal" || q.Item == "guest" || q.Item == "night" || q.Item == "eco"
	case "dry":
		return q.Item == "" && len(q.Data) < 40000
	case "preview-state":
		return q.Item == "" && len(q.Data) > 0 && len(q.Data) <= panelInput
	case "wav", "speaker":
		return q.Item == "" && len(q.Data) < 2048
	}
	return false
}

var localClient = &http.Client{Transport: &http.Transport{Proxy: nil, MaxIdleConns: 6, MaxIdleConnsPerHost: 1, IdleConnTimeout: 12 * time.Second, DisableCompression: true}, Timeout: 3 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

var reloadPyHash string
