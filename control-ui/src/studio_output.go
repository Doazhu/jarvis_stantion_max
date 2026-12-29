package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"jarviscontrol/led"
	"log"
	"net"
	"net/http"
	"os"
	"strconv"
	"sync"
	"time"
)

func validStudioRequest(q Request) bool {
	if q.Item != "" || q.Rev != "" {
		return false
	}
	switch q.Op {
	case "studio-status":
		return q.Confirm == "" && len(q.Data) == 0
	case "studio-stop":
		return q.Confirm == q.Op && len(q.Data) == 0
	case "studio-show", "studio-auto":
		return q.Confirm == q.Op && len(q.Data) > 0 && len(q.Data) <= led.MaxBytes
	}
	return false
}

func validStudioClip(data []byte) bool {
	var clip led.Clip
	return requireExact(data, &clip) && clip.Valid()
}

func studioProbe(r io.Reader) bool {
	b, err := readLimit(r, led.MaxBytes)
	var clip led.Clip
	if err != nil || !requireExact(b, &clip) {
		return false
	}
	data, err := clip.Encode()
	if err != nil {
		return false
	}
	g, err := serveStudioGIF(data)
	if err != nil {
		return false
	}
	defer g.server.Close()
	if !studioBridge(g.url, false) {
		return false
	}
	select {
	case <-g.got:
		time.Sleep(200 * time.Millisecond)
		return true
	case <-time.After(12 * time.Second):
		return false
	}
}

const noSDK = "Нет соединения с экраном через мост. Доступен макет."
const noDownload = "SDK не запросил GIF. Показ не подтверждён."
const restoring = "Запрошен возврат к часам. Проверьте экран Станции."

type studioLink func(string, bool) bool

func studioBridge(url string, endless bool) bool {
	return studioSocket(qbDir, url, endless)
}

func studioSocket(dir, url string, endless bool) bool {
	path := dir + "/studio.sock"
	info, err := os.Lstat(path)
	if err != nil || !privateDir(dir) || info.Mode()&os.ModeSocket == 0 || info.Mode().Perm() != 0600 || !owned(info) {
		return false
	}
	transport := &http.Transport{
		DisableKeepAlives: true,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", path)
		},
	}
	client := http.Client{Transport: transport, Timeout: 1500 * time.Millisecond, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	const endpoint = "http://unix/studio"
	var resp *http.Response
	if url == "" {
		resp, err = client.Get(endpoint)
	} else {
		body, _ := json.Marshal(object{"url": url, "endless": endless})
		resp, err = client.Post(endpoint, "application/json", bytes.NewReader(body))
	}
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode == http.StatusNoContent
}

type studioGIF struct {
	url    string
	got    chan struct{}
	server *http.Server
}

func (g *studioGIF) fetched() bool {
	select {
	case <-g.got:
		return true
	default:
		return false
	}
}

func serveStudioGIF(data []byte) (*studioGIF, error) {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	host, path := l.Addr().String(), "/"+nonce()+".gif"
	g := &studioGIF{url: "http://" + host + path, got: make(chan struct{})}
	var once sync.Once
	g.server = &http.Server{
		ReadTimeout: 3 * time.Second, WriteTimeout: 4 * time.Second, MaxHeaderBytes: 4 << 10, ErrorLog: log.New(io.Discard, "", 0),
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Host != host || r.RequestURI != path || r.Method != "GET" && r.Method != "HEAD" || r.ContentLength != 0 {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "image/gif")
			w.Header().Set("Content-Length", strconv.Itoa(len(data)))
			w.Header().Set("Cache-Control", "no-store")
			if r.Method == "GET" {
				if n, e := w.Write(data); e == nil && n == len(data) && http.NewResponseController(w).Flush() == nil {
					once.Do(func() { close(g.got) })
				}
			}
		}),
	}
	g.server.SetKeepAlivesEnabled(false)
	go g.server.Serve(l)
	time.AfterFunc(15*time.Second, func() { g.server.Close() })
	return g, nil
}

type studioOutput struct {
	history []change
	mu      sync.Mutex
	auto    *themeLoop
	watch   func(context.Context, chan<- string)
	marker  string
	send    studioLink
	current *studioGIF
	pending bool
	reset   bool
	retry   time.Time
	reason  string
}

func newStudioOutput(dir string, send studioLink) *studioOutput {
	s := &studioOutput{watch: watchAlice, marker: dir + "/studio.pending", send: send}
	_, err := os.Lstat(s.marker)
	s.pending = !os.IsNotExist(err)
	s.reset = s.pending
	return s
}

func (s *studioOutput) status(ready bool) Reply {
	fetched := s.current != nil && s.current.fetched()
	reason := s.reason
	if !ready {
		reason = noSDK
	} else if s.reset && reason == "" {
		reason = restoring
	}
	s.markFetched()
	left := -1
	mode := ""
	if s.auto != nil {
		mode = s.auto.active
		left = s.auto.left
		if !s.auto.timerOK && reason == "" {
			reason = "Авто · состояние таймера недоступно"
		}
	}
	return done(object{"changes": s.history, "left": left, "auto": mode, "available": ready, "active": s.current != nil && !s.reset, "fetched": fetched, "reason": reason})
}

func (s *studioOutput) handle(q Request) Reply {
	if s == nil {
		return done(object{"available": false, "reason": noSDK})
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	switch q.Op {
	case "studio-status":
		return s.status(s.send("", false))
	case "studio-stop":
		s.reason = ""
		if !s.pending {
			return s.status(s.send("", false))
		}
		if !s.stop() {
			return fail("Не удалось запросить часы. Проверьте связь с мостом.")
		}
		return s.status(true)
	case "studio-show", "studio-auto":
		var data []byte
		var gifs map[string][]byte
		if q.Op == "studio-auto" {
			gifs = parseTheme(q.Data)
			if gifs == nil {
				return outcome(errData)
			}
			data = gifs["idle"]
		} else {
			var clip led.Clip
			if !requireExact(q.Data, &clip) {
				return outcome(errData)
			}
			var err error
			data, err = clip.Encode()
			if err != nil {
				return fail(led.ErrClip.Error())
			}
		}
		if !s.send("", false) {
			return fail(noSDK)
		}
		if !s.pending {
			if atomicFile(s.marker, []byte("1\n")) != nil {
				return outcome(errPerm)
			}
			s.pending = true
		}
		s.markFetched()
		s.cancelAuto()
		if !s.draw(data, true) {
			if s.current != nil {
				s.current.server.Close()
				s.current = nil
			}
			s.reset = true
			s.retry = time.Now()
			return fail("Мост не подтвердил отправку. Запрошен возврат к часам.")
		}
		if gifs != nil {
			ctx, cancel := context.WithCancel(context.Background())
			var clips map[string]led.Clip
			json.Unmarshal(q.Data, &clips)
			s.history = nil
			s.record("idle")
			s.auto = &themeLoop{cancel: cancel, gifs: gifs, active: "idle", timerOK: true, timer: clips["timer"], left: -1, sent: time.Now()}
			go s.animate(ctx, s.auto)
		}
		s.reset = false
		s.reason = ""
		s.retry = time.Now().Add(15 * time.Second)
		return s.status(true)
	}
	return outcome(errLimits)
}

func (s *studioOutput) draw(data []byte, endless bool) bool {
	g, err := serveStudioGIF(data)
	if err != nil {
		return false
	}
	if !s.send(g.url, endless) {
		g.server.Close()
		return false
	}
	if s.current != nil {
		s.current.server.Close()
	}
	s.current = g
	return true
}

func (s *studioOutput) stop() bool {
	s.markFetched()
	s.cancelAuto()
	s.reset = true
	s.retry = time.Now().Add(16 * time.Second)
	if s.current != nil {
		s.current.server.Close()
		s.current = nil
	}
	blank := base64.StdEncoding.EncodeToString(make([]byte, led.Pixels))
	end, _ := (led.Clip{Frames: []string{blank, blank}, Delays: []int{5, 5}}).Encode()
	return s.draw(end, false)
}

func (s *studioOutput) finish() {
	if err := os.Remove(s.marker); err != nil && !errors.Is(err, os.ErrNotExist) {
		return
	}
	s.pending = false
	s.reset = false
	s.current = nil
}

func (s *studioOutput) disconnect() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pending {
		if !s.reset || s.current == nil {
			s.stop()
		}
		if s.current != nil {
			select {
			case <-s.current.got:
				s.finish()
			case <-time.After(1500 * time.Millisecond):
			}
		}
	}
}

func (s *studioOutput) recoverClock(ctx context.Context) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			s.tick(now)
		}
	}
}

func (s *studioOutput) tick(now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current != nil && s.current.fetched() {
		if s.reset {
			s.finish()
		}
		return
	}
	if now.Before(s.retry) {
		return
	}
	if !s.reset && s.current != nil {
		s.cancelAuto()
		s.reason = noDownload
		s.current.server.Close()
		s.current = nil
		s.reset = true
	}
	if s.reset && s.pending {
		if s.current != nil {
			s.reason = "SDK не загрузил завершающий GIF. Проверьте экран и повторите возврат."
			return
		}
		s.stop()
	}
}
