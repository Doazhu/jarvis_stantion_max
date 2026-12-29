package tools

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

var allowedSounds = []string{"notification", "success", "error", "timer"}

type SoundStatus struct {
	Enabled bool `json:"enabled"`
}

type DuckController interface {
	Duck(ctx context.Context, pct int) (restore func(context.Context) error, err error)
}

type SoundPlayer interface {
	Play(ctx context.Context, sound string) error
}

type SoundController struct {
	cfg    SoundsConfig
	mu     sync.Mutex
	ducker DuckController
	player SoundPlayer
	sleep  func(context.Context, time.Duration) error
}

func NewSoundController(cfg SoundsConfig) *SoundController {
	if cfg.RestoreDelayMS <= 0 {
		cfg.RestoreDelayMS = 1200
	}
	sc := &SoundController{
		cfg:   cfg,
		sleep: sleepCtx,
	}
	if cfg.BridgeURL != "" {
		hc := &http.Client{
			Timeout: 3 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
		sc.ducker = &httpDuckController{url: cfg.BridgeURL, http: hc}
		sc.player = &httpSoundPlayer{url: cfg.BridgeURL, http: hc}
	} else {
		sc.ducker = &mediaDaemonDucker{addr: "127.0.0.1:4545"}
		sc.player = &noopSoundPlayer{}
	}
	return sc
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func (s *SoundController) Status() SoundStatus {
	return SoundStatus{Enabled: s != nil && s.cfg.Enabled}
}

func (s *SoundController) Play(ctx context.Context, sound string) (bool, error) {
	if s == nil || !s.cfg.Enabled {
		return false, ErrToolNotAllowed
	}
	if !slices.Contains(allowedSounds, sound) {
		return false, ErrToolNotAllowed
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	ducked := false
	var restore func(context.Context) error
	if s.ducker != nil && s.cfg.DuckPct > 0 {
		if fn, err := s.ducker.Duck(ctx, s.cfg.DuckPct); err == nil && fn != nil {
			ducked = true
			restore = fn
		}
	}
	defer func() {
		if restore != nil {
			rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
			defer cancel()
			_ = restore(rctx)
		}
	}()
	if s.player != nil {
		if err := s.player.Play(ctx, sound); err != nil {
			return ducked, err
		}
	}
	if ducked && s.sleep != nil {
		_ = s.sleep(ctx, time.Duration(s.cfg.RestoreDelayMS)*time.Millisecond)
	}
	return ducked, nil
}

type noopSoundPlayer struct{}

func (*noopSoundPlayer) Play(context.Context, string) error { return nil }

type mediaDaemonDucker struct {
	addr string
}

func (d *mediaDaemonDucker) send(ctx context.Context, cmd string) bool {
	var dialer net.Dialer
	dialer.Timeout = 400 * time.Millisecond
	conn, err := dialer.DialContext(ctx, "tcp", d.addr)
	if err != nil {
		return false
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(800 * time.Millisecond))
	if _, err = conn.Write([]byte(cmd + "\n")); err != nil {
		return false
	}
	buf := make([]byte, 128)
	n, _ := conn.Read(buf)
	return n > 0
}

func (d *mediaDaemonDucker) Duck(ctx context.Context, pct int) (func(context.Context) error, error) {
	if !d.send(ctx, "duck "+strconv.Itoa(pct)) {
		return nil, nil
	}
	return func(rctx context.Context) error {
		d.send(rctx, "unduck")
		return nil
	}, nil
}

type httpDuckController struct {
	url  string
	http *http.Client
}

func (h *httpDuckController) Duck(ctx context.Context, pct int) (func(context.Context) error, error) {
	body, _ := json.Marshal(map[string]any{"duck_pct": pct})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(h.url, "/")+"/duck", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := h.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1024))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, errors.New("duck_failed")
	}
	return func(rctx context.Context) error {
		uReq, err := http.NewRequestWithContext(rctx, http.MethodPost, strings.TrimRight(h.url, "/")+"/unduck", nil)
		if err != nil {
			return err
		}
		uResp, err := h.http.Do(uReq)
		if err != nil {
			return err
		}
		defer uResp.Body.Close()
		_, _ = io.Copy(io.Discard, io.LimitReader(uResp.Body, 1024))
		return nil
	}, nil
}

type httpSoundPlayer struct {
	url  string
	http *http.Client
}

func (h *httpSoundPlayer) Play(ctx context.Context, sound string) error {
	body, _ := json.Marshal(map[string]string{"sound": sound})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(h.url, "/")+"/play_sound", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := h.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1024))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return errors.New("play_sound_failed")
	}
	return nil
}

func ParseSoundPhrase(text string) (string, bool) {
	cleaned := cleanRussianText(text)
	if cleaned == "" {
		return "", false
	}
	hasTrigger := strings.Contains(cleaned, "звук") || strings.Contains(cleaned, "сигнал") || strings.Contains(cleaned, "проиграй") || strings.Contains(cleaned, "воспроизведи")
	if !hasTrigger {
		return "", false
	}
	switch {
	case strings.Contains(cleaned, "уведомлен"):
		return "notification", true
	case strings.Contains(cleaned, "успех") || strings.Contains(cleaned, "готово"):
		return "success", true
	case strings.Contains(cleaned, "ошибк"):
		return "error", true
	case strings.Contains(cleaned, "таймер"):
		return "timer", true
	default:
		return "", false
	}
}
