package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image/gif"
	"io"
	"jarviscontrol/led"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func screenCmd() Request {
	p := make([]byte, led.Pixels)
	p[0], p[24], p[375], p[399] = 255, 112, 13, 3
	f := base64.StdEncoding.EncodeToString(p)
	return Request{Op: "studio-show", Confirm: "studio-show", Data: packedCompact(led.Clip{Frames: []string{f, f}, Delays: []int{32, 33}})}
}

func TestStudioHTTPAndWire(t *testing.T) {
	n := envTest(t)
	h := hubTest(t, n)
	a := signIn(t, h.handle)
	q := screenCmd()
	var urls []string
	n.led = newStudioOutput(n.dir, func(url string, endless bool) bool {
		if url == "" {
			return true
		}
		urls = append(urls, url)
		expect(t, strings.HasPrefix(url, "http://127.0.0.1:") && strings.HasSuffix(url, ".gif"))
		r, err := localClient.Get(url)
		mustOK(t, err)
		defer r.Body.Close()
		expect(t, r.StatusCode == 200 && r.Header.Get("Content-Type") == "image/gif")
		g, err := gif.DecodeAll(r.Body)
		mustOK(t, err)
		p := g.Image[0].Pix
		if endless {
			expect(t, p[0] == 255 && p[24] == 112 && p[375] == 13 && p[399] == 3)
		} else {
			expect(t, bytes.Equal(p, make([]byte, 400)) && g.LoopCount == -1)
		}
		return true
	})
	a.want(400, "POST", "/api/run", packedCompact(Request{Op: q.Op, Data: q.Data}))
	a.want(400, "POST", "/api/run", packedCompact(Request{Op: "studio-status", Confirm: "studio-status"}))
	a.want(400, "POST", "/api/run", packedCompact(Request{Op: "studio-stop", Confirm: "studio-stop", Item: "any"}))
	for _, bad := range []string{`{"url":"file:///tmp"}`, `{"frames":[],"delays":[]}`, `{"frames":["a"],"delays":[5]}`, `{"frames":[],"frames":[],"delays":[]}`} {
		badQ := q
		badQ.Data = json.RawMessage(bad)
		expect(t, !n.handle(badQ).OK && !h.handle(badQ).OK)
	}
	large := q
	large.Data = bytes.Repeat([]byte{' '}, led.MaxBytes+1)
	expect(t, !allowed(large) && len(urls) == 0)
	for range 2 {
		var r Reply
		mustOK(t, json.Unmarshal(a.want(200, "POST", "/api/run", packedCompact(q)), &r))
		expect(t, r.OK && bytes.Contains(r.Data, []byte(`"active":true`)) && bytes.Contains(r.Data, []byte(`"fetched":true`)) && !bytes.Contains(r.Data, []byte(".gif")))
	}
	expect(t, len(urls) == 2 && urls[0] != urls[1])
	live := func(rev string) Reply {
		var r Reply
		mustOK(t, json.Unmarshal(a.want(200, "POST", "/api/run", packedCompact(Request{Op: "studio-status", Rev: rev})), &r))
		expect(t, r.OK && !bytes.Contains(r.Data, []byte(".gif")))
		return r
	}
	var first struct {
		Revision string
		Clip     led.Clip
	}
	mustOK(t, json.Unmarshal(live("live").Data, &first))
	expect(t, len(first.Revision) == 64 && bytes.Equal(packedCompact(first.Clip), q.Data))
	expect(t, !bytes.Contains(live(first.Revision).Data, []byte(`"clip"`)))
	_, err := os.Stat(n.led.marker)
	mustOK(t, err)
	a.want(200, "POST", "/api/run", packedCompact(Request{Op: "studio-stop", Confirm: "studio-stop"}))
	expect(t, !bytes.Contains(live("live").Data, []byte(`"clip"`)))
	n.led.tick(time.Now())
	_, err = os.Stat(n.led.marker)
	expect(t, len(urls) == 3 && os.IsNotExist(err))
	n.led.disconnect()
	expect(t, len(urls) == 3)
}

func TestStudioRecovery(t *testing.T) {
	for _, restart := range []bool{false, true} {
		n := envTest(t)
		online := true
		draws, stops := 0, 0
		send := func(url string, endless bool) bool {
			if !online {
				return false
			}
			if url == "" {
				return true
			}
			if endless {
				draws++
			} else {
				stops++
			}
			r, err := localClient.Get(url)
			mustOK(t, err)
			_, err = io.Copy(io.Discard, r.Body)
			mustOK(t, err)
			r.Body.Close()
			return true
		}
		n.led = newStudioOutput(n.dir, send)
		n.led.tick(time.Now())
		expect(t, draws == 0 && stops == 0)
		expect(t, n.handle(screenCmd()).OK)
		online = false
		if restart {
			n.led.current.server.Close()
			n.led = newStudioOutput(n.dir, send)
			n.led.tick(time.Now())
		} else {
			n.led.disconnect()
		}
		expect(t, n.led.pending && n.led.reset && draws == 1 && stops == 0)
		online = true
		for range 3 {
			n.led.tick(time.Now().Add(time.Minute))
		}
		expect(t, !n.led.pending && !n.led.reset && stops == 1)
	}
}

func TestStudioAsset(t *testing.T) {
	g, err := serveStudioGIF([]byte("asset"))
	mustOK(t, err)
	defer g.server.Close()
	for _, variant := range []string{"HEAD", "POST", "host", "query", "other"} {
		req, _ := http.NewRequest("GET", g.url, nil)
		switch variant {
		case "host":
			req.Host = "localhost"
		case "query":
			req.URL.RawQuery = "q=1"
		case "other":
			req.URL.Path = "/"
		default:
			req.Method = variant
		}
		r, err := localClient.Do(req)
		mustOK(t, err)
		r.Body.Close()
		expect(t, !g.fetched() && (variant == "HEAD" && r.StatusCode == 200 || r.StatusCode == 404))
	}
}
func TestStudioSocket(t *testing.T) {
	d, err := os.MkdirTemp("/tmp", "jc")
	mustOK(t, err)
	defer os.RemoveAll(d)
	path := d + "/studio.sock"
	l, err := net.Listen("unix", path)
	mustOK(t, err)
	mustOK(t, os.Chmod(path, 0600))
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.RequestURI != "/studio" {
			w.WriteHeader(404)
			return
		}
		if r.Method == "POST" {
			var x struct {
				URL     string
				Endless bool
			}
			if json.NewDecoder(r.Body).Decode(&x) != nil || x.URL != "example" || !x.Endless {
				w.WriteHeader(400)
				return
			}
		}
		w.WriteHeader(204)
	}))
	server.Listener.Close()
	server.Listener = l
	server.Start()
	defer server.Close()
	expect(t, studioSocket(d, "", false) && studioSocket(d, "example", true) && !studioSocket(d, "example", false))
	mustOK(t, os.Chmod(path, 0666))
	expect(t, !studioSocket(d, "", false))
}

func TestStudioNoFalseSuccess(t *testing.T) {
	n := envTest(t)
	n.led = newStudioOutput(n.dir, func(string, bool) bool { return true })
	r := n.handle(screenCmd())
	expect(t, r.OK && bytes.Contains(r.Data, []byte(`"fetched":false`)))
	n.led.tick(time.Now().Add(time.Minute))
	defer n.led.current.server.Close()
	r = n.handle(Request{Op: "studio-status"})
	expect(t, bytes.Contains(r.Data, []byte(noDownload)) && bytes.Contains(r.Data, []byte(`"active":false`)))
}
