package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
)

type currentConfig struct{ ptr atomic.Pointer[Config] }

func (a *App) current() Config {
	if p := a.policy.ptr.Load(); p != nil {
		return *p
	}
	return a.cfg
}
func (a *App) policyUpdate() bool {
	c, e := loadConfig(a.configFile)
	if e != nil {
		return false
	}
	prior := a.cfg
	prior.PrimaryTimeoutS = c.PrimaryTimeoutS
	prior.VoiceBudgetMS = c.VoiceBudgetMS
	prior.ThinkReasoningEffort = c.ThinkReasoningEffort
	prior.ProfanityStickyTurns = c.ProfanityStickyTurns
	prior.RouteProfanityToThink = c.RouteProfanityToThink
	prior.ProfanityFallbackToThink = c.ProfanityFallbackToThink
	prior.FailoverAfterS = c.FailoverAfterS
	if prior != c {
		return false
	}
	a.policy.ptr.Store(&c)
	return true
}

type panelStatus struct {
	OK                bool   `json:"ok"`
	Configured        bool   `json:"configured"`
	TTL               int64  `json:"ttl"`
	Refresh           int64  `json:"refresh"`
	Refreshing        bool   `json:"refreshing"`
	Hint              int    `json:"hint"`
	Remaining         int    `json:"remaining"`
	Openings          int    `json:"openings"`
	Jokes             int    `json:"jokes"`
	Address           string `json:"address"`
	Language          string `json:"language"`
	Mode              string `json:"mode"`
	Effort            string `json:"effort"`
	ProfanityDirect   bool   `json:"direct"`
	ProfanityFallback bool   `json:"fallback"`
	Sticky            int    `json:"sticky"`
	PrimaryS          int    `json:"primary_s"`
	BudgetMS          int    `json:"budget_ms"`
	SafeModels        bool   `json:"safe_models"`
	PanelExt          bool   `json:"panel_ext"`
	AudioExt          bool   `json:"audio_ext"`
	Night             bool   `json:"night"`
}

func (a *App) meta() panelStatus {
	c := a.current()
	m := panelStatus{OK: true, PanelExt: true, AudioExt: true, Effort: c.ThinkReasoningEffort, ProfanityDirect: c.RouteProfanityToThink, ProfanityFallback: c.ProfanityFallbackToThink, Sticky: c.ProfanityStickyTurns, PrimaryS: c.PrimaryTimeoutS, BudgetMS: c.VoiceBudgetMS, SafeModels: c.PrimaryModel == "GigaChat-2-Pro" && c.ThinkModel == "deepseek/deepseek-v4.1-flash-1214"}
	if p, ok := a.client.(interface{ CacheStatus() (int64, int64, bool) }); ok {
		m.Configured = true
		m.TTL, m.Refresh, m.Refreshing = p.CacheStatus()
	}
	s := a.persona
	s.mu.Lock()
	defer s.mu.Unlock()
	m.Hint = s.lastHint
	m.Remaining = s.stickyRemaining
	m.Openings = len(s.state.Openings)
	m.Jokes = len(s.state.Jokes)
	m.Address = s.state.Address
	m.Language = s.state.Profanity
	if a.settings != nil {
		profile, err := a.settings.Load()
		if err != nil && profile.Version == 0 {
			m.OK = false
		}
		m.Night = profile.Night.Active(time.Now())
		switch {
		case profile.Guest.Enabled:
			m.Mode = "guest"
		case m.Night:
			m.Mode = "night"
		default:
			m.Mode = "normal"
		}
	}
	return m
}

// A condition on the hash closes the read/write gap with record() from voice turns.
// A memory restore only touches the three fields owned by the anti-repeat cache.
type stateChange struct {
	Expected  string      `json:"expected"`
	Language  string      `json:"language,omitempty"`
	Operation string      `json:"operation"`
	Memory    *voiceState `json:"memory,omitempty"`
}

func (s *personaStore) change(p stateChange) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	root, e := s.open()
	if e != nil {
		return false
	}
	defer root.Close()
	b, e := readSmall(root, stateName)
	if e != nil || p.Expected != fmt.Sprintf("%x", sha256.Sum256(b)) {
		return false
	}
	var st voiceState
	if json.Unmarshal(b, &st) != nil || st.Owner == "" {
		return false
	}
	switch p.Operation {
	case "language":
		if p.Language != "mirror" && p.Language != "contextual" && p.Language != "off" && p.Language != "free" {
			return false
		}
		st.Profanity = p.Language
	case "clear":
		st.Openings = nil
		st.Jokes = nil
		st.Address = ""
	case "recover":
		if p.Memory == nil || p.Memory.Profanity != p.Language {
			return false
		}
		switch p.Language {
		case "mirror", "off", "contextual", "free":
			st.Profanity = p.Language
		default:
			return false
		}
		st.Openings = p.Memory.Openings
		st.Jokes = p.Memory.Jokes
		st.Address = p.Memory.Address
	default:
		return false
	}
	st = normalizeState(st)
	if writeState(root, st) != nil {
		return false
	}
	s.state = st
	s.stickyRemaining = 0
	return true
}
func (a *App) panelMux() http.Handler {
	mux := http.NewServeMux()
	reply := func(w http.ResponseWriter, ok bool) {
		if !ok {
			w.WriteHeader(409)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(a.meta())
	}
	mux.HandleFunc("GET /meta", func(w http.ResponseWriter, r *http.Request) { reply(w, true) })
	mux.HandleFunc("GET /tools", func(w http.ResponseWriter, r *http.Request) {
		raw, err := json.Marshal(a.tools.Status(r.Context()))
		if err != nil || len(raw) > 32<<10 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(raw)
	})
	mux.HandleFunc("POST /reload", func(w http.ResponseWriter, r *http.Request) { reply(w, a.policyUpdate()) })
	mux.HandleFunc("POST /refresh", func(w http.ResponseWriter, r *http.Request) {
		s := a.persona
		s.mu.Lock()
		ok := s.readFiles()
		s.mu.Unlock()
		if a.settings != nil {
			_, e := a.settings.Load()
			ok = ok && e == nil
		}
		a.tools.Reload()
		smooth.Reload()
		reply(w, ok)
	})
	mux.HandleFunc("GET /volume", volumeStatus)
	mux.HandleFunc("POST /volume", volumeChange)
	mux.HandleFunc("POST /state", func(w http.ResponseWriter, r *http.Request) {
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 68<<10))
		d.DisallowUnknownFields()
		var x stateChange
		reply(w, d.Decode(&x) == nil && d.Decode(&struct{}{}) == io.EOF && svalid(x) && a.persona.change(x))
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != "control.internal" || r.URL.RawQuery != "" || r.Header.Get("Origin") != "" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		mux.ServeHTTP(w, r)
	})
}
func svalid(x stateChange) bool { return len(x.Expected) == 64 && len(x.Language) <= 16 }
func (a *App) privateListener(dir string) (net.Listener, error) {
	i, e := os.Lstat(dir)
	if e != nil || !i.IsDir() || i.Mode().Perm()&0027 != 0 || i.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) {
		return nil, os.ErrPermission
	}
	p := filepath.Join(dir, "jarvis-control.sock")
	if prev, e := os.Lstat(p); e == nil {
		if prev.Mode()&os.ModeSocket == 0 || prev.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) {
			return nil, os.ErrPermission
		}
		if c, err := net.DialTimeout("unix", p, 200*time.Millisecond); err == nil {
			c.Close()
			return nil, os.ErrExist
		}
		if e = os.Remove(p); e != nil {
			return nil, e
		}
	}
	l, e := net.Listen("unix", p)
	if e != nil {
		return nil, e
	}
	if e = os.Chmod(p, 0600); e != nil {
		l.Close()
		return nil, e
	}
	srv := http.Server{Handler: a.panelMux(), ReadHeaderTimeout: 2 * time.Second, ReadTimeout: 4 * time.Second, WriteTimeout: 5 * time.Second, IdleTimeout: 10 * time.Second, MaxHeaderBytes: 4096, ErrorLog: log.New(io.Discard, "", 0)}
	go func() { _ = srv.Serve(l) }()
	return l, nil
}
func (a *App) privateControl() {
	if os.Geteuid() != 0 || a.cfg.DataDir != stationDir || !strings.HasPrefix(a.configFile, stationDir+"/") {
		return
	}
	if _, e := a.privateListener(stationDir); e != nil {
		log.Print("private_control=disabled")
	}
}
