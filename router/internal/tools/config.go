package tools

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"jarvis-router/internal/mcp"
	"jarvis-router/internal/notes"
)

const (
	MaxConfigBytes = 64 << 10
	MaxHAEntities  = 24
)

var (
	ErrConfigInvalid = errors.New("tools_config_invalid")
	ErrConfigPerm    = errors.New("tools_config_permission")
	ErrSecretPerm    = errors.New("tools_secret_permission")

	haEntityIDRE = regexp.MustCompile(`^(light|switch|fan|climate|cover|scene|script|input_boolean|media_player|humidifier|vacuum)\.[a-z0-9_]{1,64}$`)
	allowedHAAct = []string{"on", "off", "toggle", "brightness"}
	allowedRst   = []string{"restart_tts"}

	haDomainActions = map[string][]string{
		"light":         {"on", "off", "toggle", "brightness"},
		"switch":        {"on", "off", "toggle"},
		"fan":           {"on", "off", "toggle"},
		"input_boolean": {"on", "off", "toggle"},
		"humidifier":    {"on", "off", "toggle"},
		"media_player":  {"on", "off", "toggle"},
		"cover":         {"on", "off", "toggle"},
		"climate":       {"on", "off"},
		"vacuum":        {"on", "off"},
		"scene":         {"on"},
		"script":        {"on"},
	}
)

type Config struct {
	Version       int            `json:"version"`
	HomeAssistant HAConfig       `json:"home_assistant"`
	Web           WebConfig      `json:"web"`
	Notes         NotesConfig    `json:"notes"`
	Servers       ServersConfig  `json:"servers"`
	Sounds        SoundsConfig   `json:"sounds"`
	Briefing      BriefingConfig `json:"briefing"`
	MCP           MCPConfig      `json:"mcp"`
	PIN           PINConfig      `json:"pin"`
}

type HAConfig struct {
	Enabled     bool       `json:"enabled"`
	URL         string     `json:"url"`
	TokenFile   string     `json:"token_file"`
	TimeoutMS   int        `json:"timeout_ms"`
	MaxEntities int        `json:"max_entities"`
	Entities    []HAEntity `json:"entities"`
}

type HAEntity struct {
	ID      string   `json:"id"`
	Names   []string `json:"names"`
	Actions []string `json:"actions"`
}

type WebConfig struct {
	Enabled   bool `json:"enabled"`
	TimeoutMS int  `json:"timeout_ms"`
	MaxBytes  int  `json:"max_bytes"`
	MaxChars  int  `json:"max_chars,omitempty"`
}

type NotesConfig struct {
	Enabled  bool   `json:"enabled"`
	Path     string `json:"path"`
	MaxItems int    `json:"max_items"`
}

type ServersConfig struct {
	Enabled    bool     `json:"enabled"`
	StatusURL  string   `json:"status_url"`
	RestartURL string   `json:"restart_url,omitempty"`
	TokenFile  string   `json:"token_file,omitempty"`
	TimeoutMS  int      `json:"timeout_ms,omitempty"`
	Restart    []string `json:"restart"`
}

type SoundsConfig struct {
	Enabled        bool   `json:"enabled"`
	DuckPct        int    `json:"duck_pct"`
	RestoreDelayMS int    `json:"restore_delay_ms,omitempty"`
	BridgeURL      string `json:"bridge_url,omitempty"`
}

type BriefingConfig struct {
	Enabled    bool   `json:"enabled"`
	WeatherURL string `json:"weather_url,omitempty"`
	Timezone   string `json:"timezone,omitempty"`
}

type MCPConfig struct {
	Enabled bool               `json:"enabled"`
	Servers []mcp.ServerConfig `json:"servers"`
}

type PINConfig struct {
	Mode     string `json:"mode"`
	TTLS     int    `json:"ttl_s"`
	Attempts int    `json:"attempts"`
	LockS    int    `json:"lock_s"`
}

func defaultConfig() Config {
	return Config{
		Version: 1,
		HomeAssistant: HAConfig{
			TimeoutMS:   1500,
			MaxEntities: MaxHAEntities,
		},
		Web: WebConfig{
			TimeoutMS: 6000,
			MaxBytes:  1048576,
			MaxChars:  8000,
		},
		Notes: NotesConfig{
			MaxItems: 500,
		},
		Servers: ServersConfig{
			TimeoutMS: 2000,
			Restart:   []string{},
		},
		Sounds: SoundsConfig{
			DuckPct:        30,
			RestoreDelayMS: 1200,
		},
		Briefing: BriefingConfig{
			Timezone: "Europe/Moscow",
		},
		MCP: MCPConfig{
			Servers: []mcp.ServerConfig{},
		},
		PIN: PINConfig{
			Mode:     "panel",
			TTLS:     90,
			Attempts: 3,
			LockS:    900,
		},
	}
}

func validHTTPURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != "" && u.User == nil && u.Fragment == ""
}

func validAbsPath(p string) bool {
	if p == "" || !filepath.IsAbs(p) || strings.ContainsRune(p, 0) {
		return false
	}
	return filepath.Clean(p) == p
}

func ParseConfig(data []byte) (Config, error) {
	if len(data) == 0 || len(data) > MaxConfigBytes {
		return Config{}, ErrConfigInvalid
	}
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return Config{}, ErrConfigInvalid
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &top); err != nil || top == nil {
		return Config{}, ErrConfigInvalid
	}
	for k, raw := range top {
		v := bytes.TrimSpace(raw)
		if len(v) == 0 || bytes.Equal(v, []byte("null")) {
			return Config{}, ErrConfigInvalid
		}
		if k != "version" && v[0] != '{' {
			return Config{}, ErrConfigInvalid
		}
	}
	cfg := defaultConfig()
	cfg.Version = 0
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&cfg); err != nil {
		return Config{}, ErrConfigInvalid
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return Config{}, ErrConfigInvalid
	}
	if cfg.Version != 1 {
		return Config{}, ErrConfigInvalid
	}
	if err := validateHA(cfg.HomeAssistant); err != nil {
		return Config{}, err
	}
	if cfg.Web.TimeoutMS < 500 || cfg.Web.TimeoutMS > 30000 || cfg.Web.MaxBytes < 1024 || cfg.Web.MaxBytes > 4194304 || cfg.Web.MaxChars < 200 || cfg.Web.MaxChars > 32000 {
		return Config{}, ErrConfigInvalid
	}
	if cfg.Notes.MaxItems < notes.MinMaxItems || cfg.Notes.MaxItems > notes.MaxMaxItems {
		return Config{}, ErrConfigInvalid
	}
	if cfg.Notes.Enabled && !validAbsPath(cfg.Notes.Path) {
		return Config{}, ErrConfigInvalid
	}
	if cfg.Notes.Path != "" && !validAbsPath(cfg.Notes.Path) {
		return Config{}, ErrConfigInvalid
	}
	if err := validateServers(cfg.Servers); err != nil {
		return Config{}, err
	}
	if cfg.Sounds.DuckPct < 0 || cfg.Sounds.DuckPct > 90 || cfg.Sounds.RestoreDelayMS < 100 || cfg.Sounds.RestoreDelayMS > 10000 {
		return Config{}, ErrConfigInvalid
	}
	if cfg.Sounds.BridgeURL != "" && !validHTTPURL(cfg.Sounds.BridgeURL) {
		return Config{}, ErrConfigInvalid
	}
	if cfg.Briefing.WeatherURL != "" {
		if _, err := ValidateWebURL(cfg.Briefing.WeatherURL); err != nil {
			return Config{}, ErrConfigInvalid
		}
	}
	if cfg.MCP.Servers == nil {
		cfg.MCP.Servers = []mcp.ServerConfig{}
	}
	if err := mcp.ValidateServers(cfg.MCP.Servers); err != nil {
		return Config{}, ErrConfigInvalid
	}
	if (cfg.PIN.Mode != "panel" && cfg.PIN.Mode != "spoken") || cfg.PIN.TTLS < 15 || cfg.PIN.TTLS > 600 || cfg.PIN.Attempts < 1 || cfg.PIN.Attempts > 10 || cfg.PIN.LockS < 30 || cfg.PIN.LockS > 86400 {
		return Config{}, ErrConfigInvalid
	}
	if cfg.Servers.Restart == nil {
		cfg.Servers.Restart = []string{}
	}
	return cfg, nil
}

func validateHA(h HAConfig) error {
	if h.TimeoutMS < 100 || h.TimeoutMS > 10000 || h.MaxEntities < 1 || h.MaxEntities > MaxHAEntities {
		return ErrConfigInvalid
	}
	if len(h.Entities) > h.MaxEntities || len(h.Entities) > MaxHAEntities {
		return ErrConfigInvalid
	}
	if h.URL != "" && !validHTTPURL(h.URL) {
		return ErrConfigInvalid
	}
	if h.TokenFile != "" && !validAbsPath(h.TokenFile) {
		return ErrConfigInvalid
	}
	if h.Enabled && h.URL == "" {
		return ErrConfigInvalid
	}
	seenID := make(map[string]bool, len(h.Entities))
	for _, e := range h.Entities {
		if !haEntityIDRE.MatchString(e.ID) || seenID[e.ID] || len(e.Names) == 0 || len(e.Names) > 16 || len(e.Actions) == 0 || len(e.Actions) > len(allowedHAAct) {
			return ErrConfigInvalid
		}
		seenID[e.ID] = true
		for _, n := range e.Names {
			if strings.TrimSpace(n) == "" || len([]rune(n)) > 80 {
				return ErrConfigInvalid
			}
		}
		domain, _, _ := strings.Cut(e.ID, ".")
		domainAllowed := haDomainActions[domain]
		seenAct := make(map[string]bool, len(e.Actions))
		for _, a := range e.Actions {
			if !slices.Contains(allowedHAAct, a) || !slices.Contains(domainAllowed, a) || seenAct[a] {
				return ErrConfigInvalid
			}
			seenAct[a] = true
		}
	}
	return nil
}

func validateServers(s ServersConfig) error {
	if s.TimeoutMS < 200 || s.TimeoutMS > 15000 {
		return ErrConfigInvalid
	}
	if s.StatusURL != "" && !validHTTPURL(s.StatusURL) {
		return ErrConfigInvalid
	}
	if s.RestartURL != "" && !validHTTPURL(s.RestartURL) {
		return ErrConfigInvalid
	}
	if s.TokenFile != "" && !validAbsPath(s.TokenFile) {
		return ErrConfigInvalid
	}
	seen := make(map[string]bool, len(s.Restart))
	for _, act := range s.Restart {
		if !slices.Contains(allowedRst, act) || seen[act] {
			return ErrConfigInvalid
		}
		seen[act] = true
	}
	return nil
}

func LoadConfigFile(path string) (Config, bool, error) {
	if path == "" {
		return Config{}, false, nil
	}
	info, err := os.Lstat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Config{}, false, nil
		}
		return Config{}, true, ErrConfigPerm
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() > MaxConfigBytes {
		return Config{}, true, ErrConfigPerm
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, true, err
	}
	cfg, err := ParseConfig(data)
	if err != nil {
		return Config{}, true, err
	}
	return cfg, true, nil
}

func readSecretFile(path string) (string, error) {
	if path == "" {
		return "", nil
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() > 4096 {
		return "", ErrSecretPerm
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	tok := strings.TrimSpace(string(b))
	if tok == "" || strings.ContainsAny(tok, "\r\n") {
		return "", ErrSecretPerm
	}
	return tok, nil
}
