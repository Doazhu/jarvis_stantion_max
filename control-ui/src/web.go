package main

import (
	"bytes"
	"context"
	"crypto/pbkdf2"
	"crypto/sha256"
	"crypto/subtle"
	"embed"
	"encoding/json"
	"errors"
	"io"
	"log"
	"math"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

//go:embed web/*
var ui embed.FS

const sid = "jc_session"
const rounds = 600000

type session struct {
	csrf, passID string
	login        bool
	until, abs   time.Time
}
type web struct {
	addr, dir string
	call      Invoke
	mu        sync.Mutex
	sessions  map[string]*session
	attempts  int
	cooldown  time.Time
	hashing   chan struct{}
	slots     chan struct{}
}

var getOps = map[string]string{"/api/nodes": "nodes", "/api/display/config": "display", "/api/display/frame": "frame", "/api/metrics": "metrics", "/api/tools": "tools"}
var assetKinds = map[string]string{".css": "text/css; charset=utf-8", ".js": "application/javascript; charset=utf-8", ".svg": "image/svg+xml", ".json": "application/json; charset=utf-8"}

func asset(path string) (string, string) {
	if path == "/" {
		return "index.html", "text/html; charset=utf-8"
	}
	name := strings.TrimPrefix(path, "/")
	kind := assetKinds[filepath.Ext(name)]
	if kind == "" || strings.Contains(name, "/") {
		return "", ""
	}
	return name, kind
}
func newWeb(d, addr string, fn Invoke) *web {
	return &web{dir: d, addr: addr, call: fn, sessions: map[string]*session{}, hashing: make(chan struct{}, 1), slots: make(chan struct{}, 5)}
}
func derive(raw string, salt []byte) ([]byte, error) {
	return pbkdf2.Key(sha256.New, raw, salt, rounds, 32)
}
func passwordGood(p string) bool {
	return len(p) <= 256 && utf8.ValidString(p) && utf8.RuneCountInString(strings.TrimSpace(p)) >= 12 && !strings.ContainsAny(p, "\r\n\x00")
}
func writePassword(d, p string) error {
	if !passwordGood(p) {
		return errInvalid
	}
	salt := entropy(24)
	key, e := derive(p, salt)
	if e != nil {
		return e
	}
	return atomicFile(d+"/credential", append(salt, key...))
}
func installPassword(d string) error {
	b, e := readLimit(os.Stdin, 260)
	if e != nil {
		return e
	}
	defer clear(b)
	return writePassword(d, strings.TrimSuffix(string(b), "\n"))
}
func (a *web) credential() ([]byte, string) {
	b, e := safeRead(a.dir+"/credential", 56, 0600)
	if e != nil || len(b) != 56 {
		return nil, ""
	}
	return b, sum(b)
}
func (a *web) session(w http.ResponseWriter, login bool, pass string) *session {
	now := time.Now()
	for k, s := range a.sessions {
		if !s.until.After(now) || !s.abs.After(now) {
			delete(a.sessions, k)
		}
	}
	count := 0
	var oldest string
	var age time.Time
	for k, s := range a.sessions {
		if s.login == login {
			count++
			if oldest == "" || s.until.Before(age) {
				oldest = k
				age = s.until
			}
		}
	}
	if count >= 24 {
		delete(a.sessions, oldest)
	}
	life, ttl := 8*time.Hour, 30*time.Minute
	if !login {
		life, ttl = 15*time.Minute, 15*time.Minute
	}
	key := nonce()
	s := &session{csrf: nonce(), login: login, passID: pass, until: now.Add(ttl), abs: now.Add(life)}
	a.sessions[sum([]byte(key))] = s
	http.SetCookie(w, &http.Cookie{Name: sid, Value: key, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: int(life.Seconds())})
	return s
}
func jsonOut(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func reject(w http.ResponseWriter, c int, s string) { jsonOut(w, c, fail(s)) }
func headers(h http.Header) {
	h.Set("Cache-Control", "no-store, max-age=0")
	h.Set("Content-Security-Policy", "default-src 'none'; font-src 'none'; img-src 'self' data:; style-src 'self'; script-src 'self'; connect-src 'self'; media-src 'self' blob:; frame-ancestors 'none'; base-uri 'none'; form-action 'none'; object-src 'none'")
	h.Set("X-Frame-Options", "DENY")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), usb=()")
}
func (a *web) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	headers(w.Header())
	if r.Host != a.addr || r.URL.Host != "" || r.URL.RawQuery != "" && r.URL.Path != "/api/metrics" || r.URL.ForceQuery || r.URL.RawPath != "" || r.URL.EscapedPath() != r.URL.Path || r.URL.IsAbs() {
		reject(w, 403, "Недопустимый адрес")
		return
	}
	if f := r.Header.Get("Sec-Fetch-Site"); f != "" && f != "none" && f != "same-origin" {
		reject(w, 403, "Чужой источник")
		return
	}
	path := r.URL.Path
	if r.Method == http.MethodGet {
		key, kind := asset(path)
		if key == "" && getOps[path] == "" && path != "/api/session" {
			reject(w, 404, "Нет страницы")
			return
		}
		if key != "" {
			b, e := ui.ReadFile("web/" + key)
			if e != nil {
				reject(w, 404, "Нет файла")
				return
			}
			w.Header().Set("Content-Type", kind)
			_, _ = w.Write(b)
			return
		}
	} else {
		if len(r.Header.Values("Origin")) != 1 || r.Header.Get("Origin") != "http://"+a.addr {
			reject(w, 403, "Источник запроса отклонён")
			return
		}
		if r.Method != "POST" {
			reject(w, 405, "Метод отклонён")
			return
		}
		if path != "/api/login" && path != "/api/logout" && path != "/api/run" && path != "/api/display/config" && path != "/api/display/preview-state" {
			reject(w, 404, "Нет действия")
			return
		}
	}
	pass, tag := a.credential()
	id := ""
	if c, e := r.Cookie(sid); e == nil && len(c.Value) == 64 {
		id = sum([]byte(c.Value))
	}
	a.mu.Lock()
	s := a.sessions[id]
	now := time.Now()
	if s != nil && (now.After(s.until) || now.After(s.abs) || s.login && (tag == "" || !equal(tag, s.passID))) {
		delete(a.sessions, id)
		s = nil
	}
	if path == "/api/session" {
		if s == nil {
			s = a.session(w, false, "")
		}
		state := map[string]any{"ok": true, "signed": s.login, "csrf": s.csrf, "ready": tag != ""}
		a.mu.Unlock()
		jsonOut(w, 200, state)
		return
	}
	if s == nil || (!s.login && path != "/api/login") {
		a.mu.Unlock()
		reject(w, 401, "Нужен вход")
		return
	}
	if r.Method == http.MethodGet {
		s.until = now.Add(30 * time.Minute)
		a.mu.Unlock()
		q := Request{Op: getOps[path]}
		if q.Op == "metrics" {
			switch r.URL.RawQuery {
			case "", "range=1h":
				q.Item = "1h"
			case "range=24h":
				q.Item = "24h"
			default:
				reject(w, 400, "range: допустимо 1h или 24h")
				return
			}
		}
		a.answer(w, r, q)
		return
	}
	if len(r.Header.Values("X-Jarvis-CSRF")) != 1 || !equal(s.csrf, r.Header.Get("X-Jarvis-CSRF")) {
		a.mu.Unlock()
		reject(w, 403, "Проверка сессии не прошла")
		return
	}
	if r.Header.Get("Content-Type") != "application/json" {
		a.mu.Unlock()
		reject(w, 415, "Нужен JSON")
		return
	}
	if path == "/api/logout" {
		delete(a.sessions, id)
		a.session(w, false, "")
		a.mu.Unlock()
		jsonOut(w, 200, done(true))
		return
	}
	if path == "/api/login" && now.Before(a.cooldown) {
		a.mu.Unlock()
		reject(w, 429, "Много попыток. Подождите минуту")
		return
	}
	s.until = now.Add(30 * time.Minute)
	a.mu.Unlock()
	limit := maxInput
	if path == "/api/login" {
		limit = 1536
	} else if path != "/api/run" {
		limit = panelInput
	}
	b, e := readLimit(r.Body, limit)
	if e != nil {
		reject(w, 413, "Данные слишком велики")
		return
	}
	defer clear(b)
	if path == "/api/login" {
		var x struct {
			Password string `json:"password"`
		}
		if !strict(b, &x) || len(x.Password) > 256 {
			reject(w, 400, "Проверьте пароль")
			return
		}
		if len(pass) != 56 {
			reject(w, 401, "Сначала задайте пароль с Mac")
			return
		}
		select {
		case a.hashing <- struct{}{}:
			defer func() { <-a.hashing }()
		default:
			reject(w, 429, "Уже идёт проверка")
			return
		}
		a.mu.Lock()
		wait := time.Now().Before(a.cooldown)
		a.mu.Unlock()
		if wait {
			reject(w, 429, "Много попыток. Подождите минуту")
			return
		}
		calc, e := derive(x.Password, pass[:24])
		good := e == nil && subtle.ConstantTimeCompare(calc, pass[24:]) == 1
		clear(calc)
		a.mu.Lock()
		if !good || a.sessions[id] != s {
			a.attempts++
			if a.attempts >= 5 {
				a.cooldown = time.Now().Add(time.Duration(math.Min(300, 30*math.Pow(2, float64(a.attempts-5)))) * time.Second)
			}
			a.mu.Unlock()
			reject(w, 401, "Пароль не подошёл")
			return
		}
		a.attempts = 0
		delete(a.sessions, id)
		newSession := a.session(w, true, tag)
		a.mu.Unlock()
		jsonOut(w, 200, map[string]any{"ok": true, "csrf": newSession.csrf})
		return
	}
	if path == "/api/display/config" {
		q, e := saveRequest(b)
		if e != nil {
			reject(w, 400, outcome(e).Error)
			return
		}
		a.answer(w, r, q, Request{Op: "display"})
		return
	}
	if path == "/api/display/preview-state" {
		if _, e := parsePreview(b); e != nil {
			reject(w, 400, outcome(e).Error)
			return
		}
		a.answer(w, r, Request{Op: "preview-state", Data: b})
		return
	}
	var q Request
	if !strict(b, &q) || !allowed(q) || q.Op == "clock-weather" {
		reject(w, 400, "Действие или параметры не разрешены")
		return
	}
	a.answer(w, r, q)
}
func failCode(text string, other int) int {
	switch text {
	case errData.Error(), errNodes.Error(), errPanel.Error():
		return 400
	case errConflict.Error():
		return 409
	}
	return other
}
func (a *web) answer(w http.ResponseWriter, r *http.Request, list ...Request) {
	select {
	case a.slots <- struct{}{}:
		defer func() { <-a.slots }()
	default:
		reject(w, 429, "Слишком много запросов")
		return
	}
	if r.Context().Err() != nil {
		return
	}
	q := list[len(list)-1]
	for _, first := range list[:len(list)-1] {
		if v := a.call(first); !v.OK {
			reject(w, failCode(v.Error, 503), v.Error)
			return
		}
	}
	v := a.call(q)
	if !v.OK {
		reject(w, failCode(v.Error, 409), v.Error)
		return
	}
	if q.Op == "wav" && len(v.Audio) > 0 {
		if !validWAV(v.Audio) {
			reject(w, 502, "Получены неверные аудиоданные")
			return
		}
		w.Header().Set("Content-Type", "audio/wav")
		w.Header().Set("Content-Disposition", "inline")
		_, _ = io.Copy(w, bytes.NewReader(v.Audio))
		return
	}
	if len(v.Audio) > 0 {
		reject(w, 500, "Ответ отклонён")
		return
	}
	jsonOut(w, 200, v)
}
func serve(ctx context.Context, a *web, d string) error {
	l, e := net.Listen("tcp4", a.addr)
	if e != nil {
		return e
	}
	defer l.Close()
	s := &http.Server{Handler: a, ReadHeaderTimeout: 4 * time.Second, ReadTimeout: 9 * time.Second, WriteTimeout: 75 * time.Second, IdleTimeout: 45 * time.Second, MaxHeaderBytes: 10 << 10, ErrorLog: log.New(io.Discard, "", 0)}
	go func() {
		<-ctx.Done()
		c, stop := context.WithTimeout(context.Background(), 65*time.Second)
		defer stop()
		_ = s.Shutdown(c)
	}()
	go tunnel(ctx, d)
	e = s.Serve(l)
	if errors.Is(e, http.ErrServerClosed) {
		return nil
	}
	return e
}
