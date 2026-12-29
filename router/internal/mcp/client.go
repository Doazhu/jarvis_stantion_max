package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"
)

const (
	DefaultTimeoutMS = 3000
	MinTimeoutMS     = 100
	MaxTimeoutMS     = 15000
	DefaultMaxBytes  = 16384
	MinMaxBytes      = 256
	MaxMaxBytes      = 65536
	DefaultMaxDepth  = 2
	MinMaxDepth      = 1
	MaxMaxDepth      = 4
	MaxServers       = 8
	MaxAllowedTools  = 32
)

var (
	ErrConfigInvalid   = errors.New("mcp_config_invalid")
	ErrServerNotFound  = errors.New("mcp_server_not_found")
	ErrToolNotAllowed  = errors.New("mcp_tool_not_allowed")
	ErrDepthExceeded   = errors.New("mcp_depth_exceeded")
	ErrResponseTooBig  = errors.New("mcp_response_too_large")
	ErrProtocol        = errors.New("mcp_protocol_error")
	ErrTokenPermission = errors.New("mcp_token_permission")

	serverNameRE = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,23}$`)
	toolNameRE   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)
)

type ServerConfig struct {
	Name         string   `json:"name"`
	URL          string   `json:"url"`
	TokenFile    string   `json:"token_file,omitempty"`
	TimeoutMS    int      `json:"timeout_ms,omitempty"`
	MaxBytes     int      `json:"max_bytes,omitempty"`
	MaxDepth     int      `json:"max_depth,omitempty"`
	AllowedTools []string `json:"allowed_tools"`
}

type ServerStatus struct {
	Name      string `json:"name"`
	Enabled   bool   `json:"enabled"`
	OK        bool   `json:"ok"`
	Tools     int    `json:"tools"`
	LatencyMS *int64 `json:"latency_ms"`
}

type depthKey struct{}

func DepthFromContext(ctx context.Context) int {
	if n, ok := ctx.Value(depthKey{}).(int); ok {
		return n
	}
	return 0
}

func WithDepth(ctx context.Context, depth int) context.Context {
	return context.WithValue(ctx, depthKey{}, depth)
}

func ValidateServers(servers []ServerConfig) error {
	if len(servers) > MaxServers {
		return ErrConfigInvalid
	}
	seen := make(map[string]bool, len(servers))
	for _, s := range servers {
		if !serverNameRE.MatchString(s.Name) || seen[s.Name] {
			return ErrConfigInvalid
		}
		seen[s.Name] = true
		u, err := url.Parse(s.URL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || u.Fragment != "" {
			return ErrConfigInvalid
		}
		if s.TimeoutMS != 0 && (s.TimeoutMS < MinTimeoutMS || s.TimeoutMS > MaxTimeoutMS) {
			return ErrConfigInvalid
		}
		if s.MaxBytes != 0 && (s.MaxBytes < MinMaxBytes || s.MaxBytes > MaxMaxBytes) {
			return ErrConfigInvalid
		}
		if s.MaxDepth != 0 && (s.MaxDepth < MinMaxDepth || s.MaxDepth > MaxMaxDepth) {
			return ErrConfigInvalid
		}
		if len(s.AllowedTools) == 0 || len(s.AllowedTools) > MaxAllowedTools {
			return ErrConfigInvalid
		}
		seenTools := make(map[string]bool, len(s.AllowedTools))
		for _, t := range s.AllowedTools {
			if !toolNameRE.MatchString(t) || seenTools[t] {
				return ErrConfigInvalid
			}
			seenTools[t] = true
		}
		if s.TokenFile != "" && (!strings.HasPrefix(s.TokenFile, "/") || strings.ContainsRune(s.TokenFile, 0)) {
			return ErrConfigInvalid
		}
	}
	return nil
}

type serverClient struct {
	cfg           ServerConfig
	http          *http.Client
	mu            sync.Mutex
	initialized   bool
	sessionID     string
	lastOK        bool
	lastTools     int
	lastLatencyMS *int64
	lastProbe     time.Time
	probing       bool
	seq           atomic.Int64
}

type Registry struct {
	mu      sync.RWMutex
	order   []string
	servers map[string]*serverClient
}

func NewRegistry(configs []ServerConfig, transport http.RoundTripper) (*Registry, error) {
	if err := ValidateServers(configs); err != nil {
		return nil, err
	}
	r := &Registry{
		order:   make([]string, 0, len(configs)),
		servers: make(map[string]*serverClient, len(configs)),
	}
	for _, cfg := range configs {
		if cfg.TimeoutMS == 0 {
			cfg.TimeoutMS = DefaultTimeoutMS
		}
		if cfg.MaxBytes == 0 {
			cfg.MaxBytes = DefaultMaxBytes
		}
		if cfg.MaxDepth == 0 {
			cfg.MaxDepth = DefaultMaxDepth
		}
		tr := transport
		if tr == nil {
			base := http.DefaultTransport.(*http.Transport).Clone()
			base.Proxy = nil
			base.MaxIdleConns = 4
			base.IdleConnTimeout = 15 * time.Second
			tr = base
		}
		hc := &http.Client{
			Transport: tr,
			Timeout:   time.Duration(cfg.TimeoutMS) * time.Millisecond,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
		r.order = append(r.order, cfg.Name)
		r.servers[cfg.Name] = &serverClient{cfg: cfg, http: hc}
	}
	return r, nil
}

func readTokenFile(path string) (string, error) {
	if path == "" {
		return "", nil
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() > 4096 {
		return "", ErrTokenPermission
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	tok := strings.TrimSpace(string(b))
	if tok == "" || strings.ContainsAny(tok, "\r\n") {
		return "", ErrTokenPermission
	}
	return tok, nil
}

type rpcEnvelope struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      int64           `json:"id"`
	Result  json.RawMessage `json:"result"`
	Error   *struct {
		Code int `json:"code"`
	} `json:"error"`
}

func (s *serverClient) rpc(ctx context.Context, method string, params any) (json.RawMessage, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Duration(s.cfg.TimeoutMS)*time.Millisecond)
	defer cancel()
	id := s.seq.Add(1)
	payload, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      id,
		"method":  method,
		"params":  params,
	})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.cfg.URL, bytes.NewReader(payload))
	if err != nil {
		return nil, ErrProtocol
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("MCP-Protocol-Version", "2025-03-26")
	if tok, err := readTokenFile(s.cfg.TokenFile); err != nil {
		return nil, err
	} else if tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	s.mu.Lock()
	sid := s.sessionID
	s.mu.Unlock()
	if sid != "" {
		req.Header.Set("Mcp-Session-Id", sid)
	}
	start := time.Now()
	resp, err := s.http.Do(req)
	lat := time.Since(start).Milliseconds()
	s.mu.Lock()
	s.lastLatencyMS = &lat
	s.mu.Unlock()
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, ErrProtocol
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("mcp_http_%d", resp.StatusCode)
	}
	if nextSID := strings.TrimSpace(resp.Header.Get("Mcp-Session-Id")); nextSID != "" && len(nextSID) <= 256 {
		s.mu.Lock()
		s.sessionID = nextSID
		s.mu.Unlock()
	}
	limit := int64(s.cfg.MaxBytes)
	var env rpcEnvelope
	if strings.Contains(resp.Header.Get("Content-Type"), "text/event-stream") {
		sc := bufio.NewScanner(io.LimitReader(resp.Body, limit+1))
		sc.Buffer(make([]byte, 4096), int(limit)+1)
		matched := false
		for sc.Scan() {
			line := sc.Text()
			if data, ok := strings.CutPrefix(line, "data:"); ok {
				if json.Unmarshal([]byte(strings.TrimSpace(data)), &env) == nil && env.ID == id {
					matched = true
					break
				}
			}
		}
		if err = sc.Err(); err != nil {
			return nil, ErrResponseTooBig
		}
		if !matched {
			return nil, ErrProtocol
		}
	} else {
		raw, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
		if err != nil {
			return nil, ErrProtocol
		}
		if int64(len(raw)) > limit {
			return nil, ErrResponseTooBig
		}
		if err = json.Unmarshal(raw, &env); err != nil {
			return nil, ErrProtocol
		}
	}
	if env.ID != id || env.Error != nil {
		return nil, ErrProtocol
	}
	res := bytes.TrimSpace(env.Result)
	if len(res) == 0 || res[0] != '{' {
		return nil, ErrProtocol
	}
	return res, nil
}

func (s *serverClient) ensureInit(ctx context.Context) error {
	s.mu.Lock()
	ready := s.initialized
	s.mu.Unlock()
	if ready {
		return nil
	}
	_, err := s.rpc(ctx, "initialize", map[string]any{
		"protocolVersion": "2025-03-26",
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]string{"name": "jarvis-router", "version": "1.0"},
	})
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.initialized = true
	s.mu.Unlock()
	return nil
}

func (r *Registry) ListAllowed(ctx context.Context, server string) ([]string, error) {
	if r == nil {
		return nil, ErrServerNotFound
	}
	r.mu.RLock()
	sc := r.servers[server]
	r.mu.RUnlock()
	if sc == nil {
		return nil, ErrServerNotFound
	}
	if err := sc.ensureInit(ctx); err != nil {
		sc.mu.Lock()
		sc.lastOK = false
		sc.mu.Unlock()
		return nil, err
	}
	raw, err := sc.rpc(ctx, "tools/list", map[string]any{})
	if err != nil {
		sc.mu.Lock()
		sc.lastOK = false
		sc.mu.Unlock()
		return nil, err
	}
	var out struct {
		Tools []struct {
			Name string `json:"name"`
		} `json:"tools"`
	}
	if err = json.Unmarshal(raw, &out); err != nil {
		return nil, ErrProtocol
	}
	var allowed []string
	for _, t := range out.Tools {
		if slices.Contains(sc.cfg.AllowedTools, t.Name) {
			allowed = append(allowed, t.Name)
		}
	}
	sc.mu.Lock()
	sc.lastOK = true
	sc.lastTools = len(allowed)
	sc.mu.Unlock()
	return allowed, nil
}

func (r *Registry) Call(ctx context.Context, server, tool string, args map[string]any) (string, error) {
	if r == nil {
		return "", ErrServerNotFound
	}
	r.mu.RLock()
	sc := r.servers[server]
	r.mu.RUnlock()
	if sc == nil {
		return "", ErrServerNotFound
	}
	if !slices.Contains(sc.cfg.AllowedTools, tool) {
		return "", ErrToolNotAllowed
	}
	depth := DepthFromContext(ctx)
	if depth >= sc.cfg.MaxDepth {
		return "", ErrDepthExceeded
	}
	ctx = WithDepth(ctx, depth+1)
	if err := sc.ensureInit(ctx); err != nil {
		sc.mu.Lock()
		sc.lastOK = false
		sc.mu.Unlock()
		return "", err
	}
	if args == nil {
		args = map[string]any{}
	}
	raw, err := sc.rpc(ctx, "tools/call", map[string]any{"name": tool, "arguments": args})
	if err != nil {
		sc.mu.Lock()
		sc.lastOK = false
		sc.mu.Unlock()
		return "", err
	}
	var out struct {
		IsError bool `json:"isError"`
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	}
	if err = json.Unmarshal(raw, &out); err != nil {
		return "", ErrProtocol
	}
	if out.IsError {
		return "", ErrProtocol
	}
	var parts []string
	for _, c := range out.Content {
		if c.Type == "text" && strings.TrimSpace(c.Text) != "" {
			parts = append(parts, strings.TrimSpace(c.Text))
		}
	}
	text := strings.Join(parts, " ")
	if len(text) > sc.cfg.MaxBytes {
		text = truncateUTF8(text, sc.cfg.MaxBytes)
	}
	sc.mu.Lock()
	sc.lastOK = true
	if sc.lastTools == 0 {
		sc.lastTools = len(sc.cfg.AllowedTools)
	}
	sc.mu.Unlock()
	return text, nil
}

func truncateUTF8(s string, maxBytes int) string {
	if len(s) <= maxBytes {
		return s
	}
	s = s[:maxBytes]
	for len(s) > 0 && !utf8.ValidString(s) {
		s = s[:len(s)-1]
	}
	return s
}

func (r *Registry) TriggerHealthCheck(ctx context.Context) {
	if r == nil {
		return
	}
	r.mu.RLock()
	names := make([]string, len(r.order))
	copy(names, r.order)
	r.mu.RUnlock()
	now := time.Now()
	for _, name := range names {
		r.mu.RLock()
		sc := r.servers[name]
		r.mu.RUnlock()
		if sc == nil {
			continue
		}
		sc.mu.Lock()
		due := !sc.probing && (sc.lastProbe.IsZero() || now.Sub(sc.lastProbe) >= 60*time.Second)
		if due {
			sc.probing = true
		}
		sc.mu.Unlock()
		if !due {
			continue
		}
		go func(srvName string, client *serverClient) {
			defer func() {
				client.mu.Lock()
				client.probing = false
				client.lastProbe = time.Now()
				client.mu.Unlock()
			}()
			pctx, cancel := context.WithTimeout(ctx, time.Duration(client.cfg.TimeoutMS)*time.Millisecond)
			defer cancel()
			_, _ = r.ListAllowed(pctx, srvName)
		}(name, sc)
	}
}

func (r *Registry) Status() []ServerStatus {
	if r == nil {
		return []ServerStatus{}
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]ServerStatus, 0, len(r.order))
	for _, name := range r.order {
		sc := r.servers[name]
		sc.mu.Lock()
		var latCopy *int64
		if sc.lastLatencyMS != nil {
			v := *sc.lastLatencyMS
			latCopy = &v
		}
		st := ServerStatus{Name: name, Enabled: true, OK: sc.lastOK, Tools: sc.lastTools, LatencyMS: latCopy}
		sc.mu.Unlock()
		out = append(out, st)
	}
	return out
}
