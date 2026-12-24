package main

import (
	"encoding/json"
	"jarvis-router/internal/providers"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type metricEntry struct {
	TS      int64  `json:"ts"`
	Kind    string `json:"kind"`
	Model   string `json:"model"`
	TotalMS int64  `json:"total_ms"`
	PTok    int    `json:"ptok"`
	CTok    int    `json:"ctok"`
	Err     string `json:"err,omitempty"`
}

type Metrics struct {
	cfg  Config
	mu   sync.Mutex
	rows []metricEntry
}

func NewMetrics(cfg Config) *Metrics {
	m := &Metrics{cfg: cfg}
	if data, err := tailFile(m.path(), metricsLimit); err == nil {
		for _, line := range strings.Split(string(data), "\n") {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			var e metricEntry
			if json.Unmarshal([]byte(line), &e) == nil {
				m.rows = append(m.rows, e)
			}
		}
		if len(m.rows) > 5000 {
			m.rows = append([]metricEntry(nil), m.rows[len(m.rows)-5000:]...)
		}
	}
	return m
}

func (m *Metrics) path() string {
	return filepath.Join(m.cfg.DataDir, "metrics.jsonl")
}

func (m *Metrics) Record(e metricEntry) {
	if !m.cfg.MetricsEnabled {
		return
	}
	e.TS = time.Now().Unix()
	m.mu.Lock()
	m.rows = append(m.rows, e)
	if len(m.rows) > 5000 {
		m.rows = m.rows[len(m.rows)-4000:]
	}
	line, _ := json.Marshal(e)
	_ = boundedAppend(m.path(), append(line, '\n'), metricsLimit)
	m.mu.Unlock()
}

type dayStats struct {
	Kind      string  `json:"kind"`
	Count     int     `json:"count"`
	AvgMS     float64 `json:"avg_ms"`
	PromptTok int     `json:"prompt_tok"`
	OutputTok int     `json:"output_tok"`
}

func (a *App) handleStatus(w http.ResponseWriter, r *http.Request) {
	if r.URL.RawQuery != "" || a.cfg.StatusToken != "" {
		http.Error(w, "local metadata unavailable", http.StatusForbidden)
		return
	}
	openings, jokes := a.persona.counts()
	cutoff := time.Now().Add(-24 * time.Hour).Unix()
	byKind := map[string]*dayStats{}
	var recentErrs []string
	a.metrics.mu.Lock()
	rows := len(a.metrics.rows)
	for i := len(a.metrics.rows) - 1; i >= 0 && len(a.metrics.rows)-i <= 5000; i-- {
		e := a.metrics.rows[i]
		if e.TS >= cutoff {
			s := byKind[e.Kind]
			if s == nil {
				s = &dayStats{Kind: e.Kind}
				byKind[e.Kind] = s
			}
			s.Count++
			s.AvgMS += float64(e.TotalMS)
			s.PromptTok += e.PTok
			s.OutputTok += e.CTok
		}
		if e.Err != "" && len(recentErrs) < 10 {
			// Old metric files may contain provider diagnostics.
			recentErrs = append([]string{"upstream_error"}, recentErrs...)
		}
	}
	a.metrics.mu.Unlock()
	kinds := make([]dayStats, 0, len(byKind))
	for _, s := range byKind {
		if s.Count > 0 {
			s.AvgMS = s.AvgMS / float64(s.Count)
		}
		kinds = append(kinds, *s)
	}
	resp := map[string]any{
		"uptime_s":        int(time.Since(a.started).Seconds()),
		"primary_model":   a.cfg.PrimaryModel,
		"think_model":     a.cfg.ThinkModel,
		"memory":          map[string]any{"enabled": true, "recent_openings": openings, "recent_jokes": jokes},
		"voice_budget_ms": a.current().VoiceBudgetMS,
		"providers_ready": a.client != nil,
		"metrics_24h":     kinds,
		"metrics_rows":    rows,
		"recent_errors":   recentErrs,
		"spotify_playing": spotifyState(),
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}

func (a *App) handleModels(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"object": "list", "data": []any{
		map[string]string{"id": a.cfg.PrimaryModel, "object": "model", "owned_by": providers.Primary},
		map[string]string{"id": a.cfg.ThinkModel, "object": "model", "owned_by": providers.Think},
	}})
}
