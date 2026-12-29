package tools

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

type ServersStatus struct {
	Enabled bool     `json:"enabled"`
	Restart []string `json:"restart"`
}

type NodeHealth struct {
	Status  string `json:"status"`
	Metrics struct {
		CPUPct      *float64 `json:"cpu_pct"`
		Load        *float64 `json:"load"`
		RAMUsedMiB  *float64 `json:"ram_used_mib"`
		RAMTotalMiB *float64 `json:"ram_total_mib"`
		TempC       *float64 `json:"temp_c"`
		UptimeS     *int64   `json:"uptime_s"`
	} `json:"metrics"`
	Services []struct {
		Name      string `json:"name"`
		Health    string `json:"health"`
		LatencyMS *int64 `json:"latency_ms"`
		RSSMiB    *int64 `json:"rss_mib"`
	} `json:"services"`
}

type ServerOps struct {
	cfg       ServersConfig
	http      *http.Client
	restartFn func(context.Context, string) error
}

func NewServerOps(cfg ServersConfig, transport http.RoundTripper) *ServerOps {
	tr := transport
	if tr == nil {
		base := http.DefaultTransport.(*http.Transport).Clone()
		base.Proxy = nil
		base.MaxIdleConns = 2
		base.IdleConnTimeout = 15 * time.Second
		tr = base
	}
	return &ServerOps{
		cfg: cfg,
		http: &http.Client{
			Transport: tr,
			Timeout:   time.Duration(cfg.TimeoutMS) * time.Millisecond,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

func (s *ServerOps) Status() ServersStatus {
	if s == nil || !s.cfg.Enabled {
		return ServersStatus{Enabled: false, Restart: []string{}}
	}
	r := make([]string, len(s.cfg.Restart))
	copy(r, s.cfg.Restart)
	return ServersStatus{Enabled: true, Restart: r}
}

func (s *ServerOps) AllowRestart(action string) bool {
	return s != nil && s.cfg.Enabled && slices.Contains(s.cfg.Restart, action)
}

func (s *ServerOps) FetchHealth(ctx context.Context) (NodeHealth, error) {
	if s == nil || !s.cfg.Enabled || s.cfg.StatusURL == "" {
		return NodeHealth{}, errors.New("servers_unconfigured")
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(s.cfg.TimeoutMS)*time.Millisecond)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.cfg.StatusURL, nil)
	if err != nil {
		return NodeHealth{}, err
	}
	if s.cfg.TokenFile != "" {
		tok, err := readSecretFile(s.cfg.TokenFile)
		if err != nil {
			return NodeHealth{}, err
		}
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	resp, err := s.http.Do(req)
	if err != nil {
		return NodeHealth{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return NodeHealth{}, fmt.Errorf("servers_http_%d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 32<<10+1))
	if err != nil || len(raw) > 32<<10 {
		return NodeHealth{}, errors.New("servers_body_invalid")
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return NodeHealth{}, errors.New("servers_body_invalid")
	}
	var h NodeHealth
	if err = json.Unmarshal(trimmed, &h); err != nil {
		return NodeHealth{}, err
	}
	return h, nil
}

func FormatNodeHealth(h NodeHealth) string {
	var parts []string
	switch h.Status {
	case "online":
		parts = append(parts, "Сервер в сети.")
	case "degraded":
		parts = append(parts, "Сервер работает с предупреждениями.")
	default:
		parts = append(parts, "Состояние сервера получено.")
	}
	var stats []string
	if h.Metrics.CPUPct != nil {
		stats = append(stats, fmt.Sprintf("процессор %d процентов", int(math.Round(*h.Metrics.CPUPct))))
	}
	if h.Metrics.RAMUsedMiB != nil && h.Metrics.RAMTotalMiB != nil && *h.Metrics.RAMTotalMiB > 0 {
		stats = append(stats, fmt.Sprintf("память %d из %d мегабайт", int(math.Round(*h.Metrics.RAMUsedMiB)), int(math.Round(*h.Metrics.RAMTotalMiB))))
	}
	if h.Metrics.TempC != nil {
		stats = append(stats, fmt.Sprintf("температура %d градусов", int(math.Round(*h.Metrics.TempC))))
	}
	if len(stats) > 0 {
		r, sz := utf8.DecodeRuneInString(stats[0])
		head := string(unicode.ToUpper(r)) + stats[0][sz:]
		if len(stats) == 1 {
			parts = append(parts, head+".")
		} else {
			parts = append(parts, head+", "+strings.Join(stats[1:], ", ")+".")
		}
	}
	var down []string
	for _, svc := range h.Services {
		if svc.Health != "ok" {
			down = append(down, svc.Name)
		}
	}
	if len(down) > 0 {
		parts = append(parts, "Не отвечают сервисы: "+strings.Join(down, ", ")+".")
	} else if len(h.Services) > 0 {
		parts = append(parts, "Все сервисы работают штатно.")
	}
	return strings.Join(parts, " ")
}

func (s *ServerOps) Restart(ctx context.Context, action string) error {
	if !s.AllowRestart(action) {
		return ErrToolNotAllowed
	}
	if s.restartFn != nil {
		return s.restartFn(ctx, action)
	}
	if s.cfg.RestartURL == "" {
		return errors.New("restart_unconfigured")
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(s.cfg.TimeoutMS)*time.Millisecond)
	defer cancel()
	body, err := json.Marshal(map[string]string{"action": action})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.cfg.RestartURL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if s.cfg.TokenFile != "" {
		tok, err := readSecretFile(s.cfg.TokenFile)
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	resp, err := s.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("restart_http_%d", resp.StatusCode)
	}
	return nil
}
