package main

// Local, offline browser harness. This file is excluded from production builds.
import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

func TestPreview(t *testing.T) {
	if os.Getenv("JC_PREVIEW") != "1" {
		t.Log("Interactive WKWebView exercise runs separately")
		return
	}
	n := envTest(t)
	s := n.store
	for _, k := range []string{"persona-advanced", "persona-primary"} {
		s.files[k] = n.dir + "/" + k
		mustOK(t, atomicFile(s.files[k], []byte("Формулируй ответ кратко и ясно.")))
	}
	_, e := s.backup("persona-core", "manual", []byte("Отвечай коротко."))
	mustOK(t, e)
	password := os.Getenv("JC_EPHEMERAL")
	if !passwordGood(password) {
		t.Fatal("missing ephemeral password")
	}
	mustOK(t, writePassword(n.dir, password))
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	mustOK(t, e)
	defer l.Close()
	addr := l.Addr().String()
	h := hubTest(t, n)
	s.files["audio"] = n.dir + "/smooth-audio.json"
	loud := object{"ok": true, "configured": true, "enabled": true, "index": 42, "steps": 100, "percent": 42, "target": 42, "ceiling": 60, "db": -27.9, "register": 151, "ramping": false}
	n.led = newStudioOutput(n.dir, func(url string, endless bool) bool {
		if url == "" {
			return true
		}
		r, e := localClient.Get(url)
		if e != nil {
			return false
		}
		defer r.Body.Close()
		_, err := io.Copy(io.Discard, r.Body)
		return err == nil && r.StatusCode == 200
	})
	listening, _, _ := listeningFixture(t)
	n.led.listening = &listeningSync{store: listening, wake: make(chan struct{}, 1)}
	go n.led.maintainListening(t.Context())
	go n.led.recoverClock(t.Context())
	n.led.watch = func(ctx context.Context, ch chan<- string) {
		n.led.mu.Lock()
		auto := n.led.auto != nil
		n.led.mu.Unlock()
		if auto {
			ch <- "speaking"
		}
		<-ctx.Done()
	}
	a := newWeb(n.dir, addr, func(q Request) Reply {
		switch q.Op {
		case "studio-show", "studio-auto", "studio-clock", "studio-program", "studio-stop", "studio-status":
			return h.handle(q)
		case "board", "nodes", "display", "frame", "preview-state", "pack-check":
			makeSvc := func(pid, rss, code int) object {
				return service(procEntry{pid: pid, rss: rss * 1024, start: 50000 + pid*60}, 180400, code)
			}
			st := object{"mem": 825 * 1024, "swap": 323 * 1024, "total": 2 << 20, "swapTotal": 1024 * 1024, "temp": 53.6, "cpu": 12.9, "rx": 12.4, "tx": 3.1, "disk": 3448, "diskTotal": 10934, "uptime": 185667, "mic": true, "ca": true, "takes": 55, "services": object{"bridge": makeSvc(2011, 32, 200), "router": makeSvc(2404, 13, 200), "wake": makeSvc(2051, 40, 200), "agent": makeSvc(2612, 11, -1)}, "model": "GigaChat-2-Pro", "hardware": hardware{"fb4", "fb5", true, panelSDK, true, false}, "audio": object{"state": 2, "volume": 45, "mute": false, "speaker": true}, "meta": object{"ok": true, "mode": "normal", "safe_models": true, "configured": true, "language": "mirror", "hint": 2, "openings": 3, "jokes": 2, "ttl": 0, "budget_ms": 44000}, "bridge": object{"external_tts_enabled": true, "routing_revision": "387c357c12e99ddc", "routing_rules": 12, "routing_default_route": "llm", "replace_yandex_tts": true}}
			r := object{"mem": 1062 * 1024, "swap": 386 * 1024, "total": 4 << 20, "swapTotal": 2048 * 1024, "cpu": 6.1, "rx": 40.2, "tx": 8.7, "temp": 38.5, "disk": 45900, "diskTotal": 56000, "uptime": 301200, "rtf": .31, "voice": "puriso", "services": object{"ha": makeSvc(1603, 225, 302), "piper": makeSvc(1701, 193, 200), "http": makeSvc(1700, 11, 200), "ttsSSH": makeSvc(1802, 4, -1), "haSSH": makeSvc(1632, 4, 200), "panel": makeSvc(2603, 12, -1), "link": makeSvc(2610, 4, -1)}}
			seed(h, st, r)
			return h.handle(q)
		case "metrics":
			return done(sampleMetrics(q.Item, time.Now()))
		case "tools":
			return done(sampleTools(time.Now()))
		case "events":
			return done(object{"events": []Metric{{Time: time.Now().Unix(), Route: "llm", TTS: "piper", Provider: "tts", Reason: "ok", Latency: 890}, {Time: time.Now().Unix(), Route: "think", Provider: "polza", Match: true, Latency: 603, HTTP: 200, Calls: 1, Length: 75}}, "failures": 0, "count": 1})
		case "budget":
			p := []period{{Responses: 1, Calls: 1, In: 123, Out: 12, MS: 784}, {}, {}}
			return done(object{"periods": object{"all": p, "polza": p, "gigachat": p, "combined": p}, "first": time.Now().Unix(), "status": object{"polza": 200}})
		case "read", "dry", "catalog", "diff", "mode", "save", "restore", "forget":
			if q.Item == "display" || addonKey(q.Item) {
				return h.handle(q)
			}
			r := n.handle(q)
			if !json.Valid(r.Data) && r.OK {
				return fail("invalid")
			}
			return r
		case "volume":
			return done(loud)
		case "volume-set":
			var o volumeOrder
			if !strict(q.Data, &o) || !o.valid() || q.Confirm != "volume-set" {
				return outcome(errData)
			}
			if o.Percent != nil {
				loud["index"], loud["percent"], loud["target"] = min(*o.Percent, 60), min(*o.Percent, 60), min(*o.Percent, 60)
			}
			return done(loud)
		case "wav":
			return fail("Тестовая фраза отклонена")
		default:
			return outcome(errLimits)
		}
	})
	if !strings.HasPrefix(addr, "127.0.0.1:") {
		t.Fatal("bad address")
	}
	fmt.Println("offline", addr)
	// No device calls. All settings live in a temporary directory.
	srv := &http.Server{Handler: a, ReadHeaderTimeout: time.Second * 3}
	go srv.Serve(l)
	defer srv.Close()
	var line string
	fmt.Scanln(&line)
}
func TestVisibility(t *testing.T) {
	b, e := ui.ReadFile("web/app.js")
	mustOK(t, e)
	for _, term := range []string{"document.visibilityState==='visible'", "if(visible())refresh();else stop()", "foreground.abort()", "clearTimeout(pollTimer)", "setTimeout(refresh,4800)"} {
		if !strings.Contains(string(b), term) {
			t.Fatal("polling guard")
		}
	}
}
