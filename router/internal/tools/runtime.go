package tools

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"jarvis-router/internal/mcp"
	"jarvis-router/internal/notes"
)

type WebStatus struct {
	Enabled bool `json:"enabled"`
}

type MCPStatus struct {
	Enabled bool               `json:"enabled"`
	Servers []mcp.ServerStatus `json:"servers"`
}

type ToolsStatus struct {
	Configured    bool           `json:"configured"`
	Error         string         `json:"error"`
	HomeAssistant HAStatus       `json:"home_assistant"`
	Web           WebStatus      `json:"web"`
	Notes         NotesStatus    `json:"notes"`
	Servers       ServersStatus  `json:"servers"`
	Sounds        SoundStatus    `json:"sounds"`
	Briefing      BriefingStatus `json:"briefing"`
	MCP           MCPStatus      `json:"mcp"`
	PIN           PINStatus      `json:"pin"`
}

type SummaryResult struct {
	Text         string
	Provider     string
	Model        string
	HTTPStatus   int
	PromptTokens int
	OutputTokens int
	Calls        int
	Valid        bool
}

type VoiceContext struct {
	Guest     bool
	Summarize func(ctx context.Context, system, user string) SummaryResult
}

type VoiceOutcome struct {
	Route        string
	Provider     string
	Model        string
	Text         string
	HTTPStatus   int
	PromptTokens int
	OutputTokens int
	Calls        int
	Valid        bool
}

type Runtime struct {
	mu         sync.RWMutex
	path       string
	configured bool
	errMsg     string
	notesErr   string
	cfg        Config
	reg        *Registry
	ha         *HomeAssistant
	web        *WebFetcher
	notes      *notes.Store
	servers    *ServerOps
	sounds     *SoundController
	ducker     LocalDucker
	mcp        *mcp.Registry
	pin        *PINManager
	bgCtx      context.Context
	bgCancel   context.CancelFunc
	now        func() time.Time
	transport  http.RoundTripper
}

func Load(path string) *Runtime {
	rt := &Runtime{
		path: path,
		now:  time.Now,
		pin:  NewPINManager(defaultConfig().PIN),
	}
	rt.Reload()
	return rt
}

func (rt *Runtime) Close() error {
	if rt == nil {
		return nil
	}
	rt.mu.Lock()
	defer rt.mu.Unlock()
	if rt.bgCancel != nil {
		rt.bgCancel()
		rt.bgCancel = nil
	}
	if rt.notes != nil {
		err := rt.notes.Close()
		rt.notes = nil
		return err
	}
	return nil
}

func (rt *Runtime) UseDucker(d LocalDucker) {
	if rt == nil {
		return
	}
	rt.mu.Lock()
	defer rt.mu.Unlock()
	rt.ducker = d
	if rt.sounds != nil {
		rt.sounds.local = d
	}
}

func (rt *Runtime) Reload() {
	if rt == nil {
		return
	}
	cfg, exists, err := LoadConfigFile(rt.path)
	rt.mu.Lock()
	defer rt.mu.Unlock()
	if rt.bgCancel != nil {
		rt.bgCancel()
		rt.bgCancel = nil
	}
	if rt.notes != nil {
		_ = rt.notes.Close()
		rt.notes = nil
	}
	if rt.pin == nil {
		rt.pin = NewPINManager(defaultConfig().PIN)
	}
	rt.configured = exists
	rt.errMsg = ""
	rt.notesErr = ""
	rt.cfg = Config{}
	rt.reg = nil
	rt.ha = nil
	rt.web = nil
	rt.servers = nil
	rt.sounds = nil
	rt.mcp = nil
	if !exists {
		return
	}
	if err != nil {
		if errors.Is(err, ErrConfigPerm) {
			rt.errMsg = "неверные права файла настроек"
		} else {
			rt.errMsg = "ошибка конфигурации инструментов"
		}
		return
	}
	rt.bgCtx, rt.bgCancel = context.WithCancel(context.Background())
	rt.applyConfigLocked(cfg)
}

func (rt *Runtime) currentTime() time.Time {
	rt.mu.RLock()
	fn := rt.now
	rt.mu.RUnlock()
	if fn == nil {
		return time.Now()
	}
	return fn()
}

func (rt *Runtime) applyConfigLocked(cfg Config) {
	rt.cfg = cfg
	rt.pin.Reconfigure(cfg.PIN)
	reg := NewRegistry()
	if cfg.HomeAssistant.Enabled {
		ha := NewHomeAssistant(cfg.HomeAssistant, rt.transport)
		rt.ha = ha
		ha.TriggerHealthCheck(rt.bgCtx)
		_ = reg.Register(ToolSpec{
			Name:             "home_assistant",
			Timeout:          time.Duration(cfg.HomeAssistant.TimeoutMS) * time.Millisecond,
			MaxDepth:         1,
			MaxResponseBytes: 512,
			NonReentrant:     true,
			Handler: func(ctx context.Context, args map[string]any) (string, error) {
				phrase, _ := args["text"].(string)
				reply, handled, err := ha.Handle(ctx, phrase)
				if !handled {
					return "", ErrToolNotAllowed
				}
				return reply, err
			},
		})
	}
	if cfg.Web.Enabled {
		web := NewWebFetcher(cfg.Web)
		rt.web = web
		_ = reg.Register(ToolSpec{
			Name:             "read_webpage",
			Timeout:          time.Duration(cfg.Web.TimeoutMS) * time.Millisecond,
			MaxDepth:         1,
			MaxResponseBytes: cfg.Web.MaxChars * 4,
			NonReentrant:     true,
			Handler: func(ctx context.Context, args map[string]any) (string, error) {
				rawURL, _ := args["url"].(string)
				page, err := web.Fetch(ctx, rawURL)
				if err != nil {
					return "", err
				}
				return strings.ReplaceAll(page.Title, "\n", " ") + "\n" + page.Text, nil
			},
		})
	}
	if cfg.Notes.Enabled {
		st, err := notes.Open(cfg.Notes.Path, cfg.Notes.MaxItems)
		if err != nil {
			rt.notesErr = "ошибка открытия базы заметок"
		} else {
			rt.notes = st
			_ = reg.Register(ToolSpec{
				Name:             "notes",
				Timeout:          2 * time.Second,
				MaxDepth:         1,
				MaxResponseBytes: 2048,
				NonReentrant:     true,
				Handler: func(ctx context.Context, args map[string]any) (string, error) {
					intent, _ := args["intent"].(NotesIntent)
					return runNotesIntent(ctx, st, intent)
				},
			})
		}
	}
	if cfg.Servers.Enabled {
		srv := NewServerOps(cfg.Servers, rt.transport)
		rt.servers = srv
		_ = reg.Register(ToolSpec{
			Name:             "server_status",
			Timeout:          time.Duration(cfg.Servers.TimeoutMS) * time.Millisecond,
			MaxDepth:         1,
			MaxResponseBytes: 1024,
			NonReentrant:     true,
			Handler: func(ctx context.Context, args map[string]any) (string, error) {
				h, err := srv.FetchHealth(ctx)
				if err != nil {
					return "", err
				}
				return FormatNodeHealth(h), nil
			},
		})
		_ = reg.Register(ToolSpec{
			Name:             "server_restart",
			Timeout:          time.Duration(cfg.Servers.TimeoutMS) * time.Millisecond,
			MaxDepth:         1,
			MaxResponseBytes: 256,
			NonReentrant:     true,
			Handler: func(ctx context.Context, args map[string]any) (string, error) {
				act, _ := args["action"].(string)
				if err := srv.Restart(ctx, act); err != nil {
					return "", err
				}
				return "Перезапускаю TTS.", nil
			},
		})
	}
	if cfg.Sounds.Enabled {
		snd := NewSoundController(cfg.Sounds)
		snd.local = rt.ducker
		rt.sounds = snd
		_ = reg.Register(ToolSpec{
			Name:             "play_sound",
			Timeout:          5 * time.Second,
			MaxDepth:         1,
			MaxResponseBytes: 256,
			NonReentrant:     true,
			Handler: func(ctx context.Context, args map[string]any) (string, error) {
				name, _ := args["sound"].(string)
				if _, err := snd.Play(ctx, name); err != nil {
					return "", err
				}
				return "Воспроизвёл сигнал.", nil
			},
		})
	}
	if cfg.Briefing.Enabled {
		if rt.web == nil && cfg.Briefing.WeatherURL != "" {
			rt.web = NewWebFetcher(cfg.Web)
		}
		bNotes, bServers, bWeb := rt.notes, rt.servers, rt.web
		_ = reg.Register(ToolSpec{
			Name:             "briefing",
			Timeout:          5 * time.Second,
			MaxDepth:         1,
			MaxResponseBytes: 2048,
			NonReentrant:     true,
			Handler: func(ctx context.Context, args map[string]any) (string, error) {
				period, _ := args["period"].(string)
				return buildBriefing(ctx, period, cfg.Briefing, rt.currentTime(), bNotes, bServers, bWeb), nil
			},
		})
	}
	if cfg.MCP.Enabled && len(cfg.MCP.Servers) > 0 {
		mreg, err := mcp.NewRegistry(cfg.MCP.Servers, rt.transport)
		if err == nil {
			rt.mcp = mreg
			mreg.TriggerHealthCheck(rt.bgCtx)
			_ = reg.Register(ToolSpec{
				Name:             "mcp_call",
				Timeout:          15 * time.Second,
				MaxDepth:         2,
				MaxResponseBytes: 4096,
				Handler: func(ctx context.Context, args map[string]any) (string, error) {
					server, _ := args["server"].(string)
					tool, _ := args["tool"].(string)
					params, _ := args["args"].(map[string]any)
					return mreg.Call(ctx, server, tool, params)
				},
			})
		}
	}
	rt.reg = reg
}

func (rt *Runtime) Active() bool {
	if rt == nil {
		return false
	}
	rt.mu.RLock()
	defer rt.mu.RUnlock()
	if !rt.configured || rt.errMsg != "" {
		return false
	}
	return rt.ha != nil || rt.web != nil || rt.notes != nil || rt.servers != nil || rt.sounds != nil || rt.cfg.Briefing.Enabled || rt.mcp != nil
}

func (rt *Runtime) Status(ctx context.Context) ToolsStatus {
	if rt == nil {
		return ToolsStatus{
			Servers: ServersStatus{Restart: []string{}},
			MCP:     MCPStatus{Servers: []mcp.ServerStatus{}},
			PIN:     PINStatus{Mode: "panel"},
		}
	}
	rt.mu.RLock()
	configured := rt.configured
	errMsg := rt.errMsg
	notesErr := rt.notesErr
	cfg := rt.cfg
	ha := rt.ha
	st := rt.notes
	srv := rt.servers
	snd := rt.sounds
	mreg := rt.mcp
	pin := rt.pin
	bgCtx := rt.bgCtx
	rt.mu.RUnlock()

	out := ToolsStatus{
		Configured: configured,
		Error:      errMsg,
		Servers:    ServersStatus{Restart: []string{}},
		MCP:        MCPStatus{Servers: []mcp.ServerStatus{}},
		PIN:        PINStatus{Mode: "panel"},
	}
	if pin != nil {
		out.PIN = pin.Status()
	}
	if !configured || errMsg != "" {
		return out
	}
	if notesErr != "" {
		out.Error = notesErr
	}
	if ha != nil && bgCtx != nil {
		ha.TriggerHealthCheck(bgCtx)
	}
	out.HomeAssistant = ha.Status()
	out.Web = WebStatus{Enabled: cfg.Web.Enabled}
	if cfg.Notes.Enabled && st != nil {
		out.Notes.Enabled = true
		if c, err := st.Counts(ctx); err == nil {
			out.Notes.Notes = c.Notes
			out.Notes.Shopping = c.Shopping
			out.Notes.Reminders = c.Reminders
		}
	}
	out.Servers = srv.Status()
	out.Sounds = snd.Status()
	out.Briefing = BriefingStatus{Enabled: cfg.Briefing.Enabled}
	if cfg.MCP.Enabled {
		out.MCP.Enabled = true
		if mreg != nil && bgCtx != nil {
			mreg.TriggerHealthCheck(bgCtx)
		}
		out.MCP.Servers = mreg.Status()
	}
	return out
}

func isRestartTTSPhrase(text string) bool {
	c := cleanRussianText(text)
	if !strings.Contains(c, "перезапусти") && !strings.Contains(c, "перезагрузи") && !strings.Contains(c, "рестарт") {
		return false
	}
	return strings.Contains(c, "tts") || strings.Contains(c, "ттс") || strings.Contains(c, "piper") || strings.Contains(c, "пайпер") || strings.Contains(c, "голос") || strings.Contains(c, "синтез")
}

func isServerStatusPhrase(text string) bool {
	c := cleanRussianText(text)
	if strings.Contains(c, "сервер") && (strings.Contains(c, "состояни") || strings.Contains(c, "статус") || strings.Contains(c, "дела") || strings.Contains(c, "памят") || strings.Contains(c, "нагрузк") || strings.Contains(c, "температур")) {
		return true
	}
	if (strings.Contains(c, "edge") || strings.Contains(c, "эдж")) && (strings.Contains(c, "состояни") || strings.Contains(c, "статус") || strings.Contains(c, "дела") || strings.Contains(c, "памят")) {
		return true
	}
	return false
}

func isWebReadPhrase(text string) bool {
	c := cleanRussianText(text)
	return strings.Contains(c, "прочитай") || strings.Contains(c, "перескаж") || strings.Contains(c, "открой") || strings.Contains(c, "страниц") || strings.Contains(c, "сайт") || strings.Contains(c, "ссылк") || strings.Contains(c, "стать")
}

func webFetchBudget(ctx context.Context, cfgTimeoutMS int) (context.Context, context.CancelFunc) {
	want := time.Duration(cfgTimeoutMS) * time.Millisecond
	if want <= 0 {
		want = 6 * time.Second
	}
	if dl, ok := ctx.Deadline(); ok {
		rem := time.Until(dl)
		if rem <= 0 {
			return context.WithTimeout(ctx, time.Millisecond)
		}
		if rem > 3*time.Second && rem-3*time.Second < want {
			want = rem - 3*time.Second
		} else if rem < want {
			want = rem
		}
	}
	return context.WithTimeout(ctx, want)
}

func (rt *Runtime) HandleVoice(ctx context.Context, text string, vctx VoiceContext) (VoiceOutcome, bool) {
	if !rt.Active() {
		return VoiceOutcome{}, false
	}
	rt.mu.RLock()
	cfg := rt.cfg
	reg := rt.reg
	ha := rt.ha
	web := rt.web
	st := rt.notes
	srv := rt.servers
	pin := rt.pin
	nowFn := rt.now
	rt.mu.RUnlock()

	if cfg.Servers.Enabled && pin != nil && pin.IsPending() {
		if code, ok := ParseSpokenPIN(text); ok {
			if vctx.Guest {
				return VoiceOutcome{Route: "local_pin", Provider: "none", Model: "local", Text: "В гостевом режиме управление серверами недоступно.", Valid: true}, true
			}
			action, rem, err := pin.Verify(code)
			if err != nil {
				switch {
				case errors.Is(err, ErrPINLocked):
					return VoiceOutcome{Route: "local_pin", Provider: "none", Model: "local", Text: "Слишком много неверных попыток. Перезапуск временно заблокирован.", Valid: true}, true
				case errors.Is(err, ErrPINExpired):
					return VoiceOutcome{Route: "local_pin", Provider: "none", Model: "local", Text: "Срок действия кода истёк. Запросите перезапуск ещё раз.", Valid: true}, true
				default:
					return VoiceOutcome{Route: "local_pin", Provider: "none", Model: "local", Text: fmt.Sprintf("Неверный код. Осталось попыток: %d.", rem), Valid: true}, true
				}
			}
			reply, err := reg.Execute(ctx, "server_restart", map[string]any{"action": action})
			if err != nil {
				return VoiceOutcome{Route: "local_servers", Provider: "none", Model: "local", Text: "Код принят, но выполнить перезапуск не удалось.", Valid: true}, true
			}
			return VoiceOutcome{Route: "local_servers", Provider: "none", Model: "local", Text: "Код принят. " + reply, Valid: true}, true
		}
	}

	if cfg.Servers.Enabled && isRestartTTSPhrase(text) {
		if vctx.Guest {
			return VoiceOutcome{Route: "local_servers", Provider: "none", Model: "local", Text: "В гостевом режиме управление серверами недоступно.", Valid: true}, true
		}
		if !srv.AllowRestart("restart_tts") {
			return VoiceOutcome{Route: "local_servers", Provider: "none", Model: "local", Text: "Перезапуск TTS не разрешён в настройках.", Valid: true}, true
		}
		spokenCode, err := pin.Request("restart_tts")
		if err != nil {
			if errors.Is(err, ErrPINLocked) {
				return VoiceOutcome{Route: "local_pin", Provider: "none", Model: "local", Text: "Подтверждение временно заблокировано. Попробуйте позже.", Valid: true}, true
			}
			return VoiceOutcome{Route: "local_pin", Provider: "none", Model: "local", Text: "Не удалось создать код подтверждения.", Valid: true}, true
		}
		if spokenCode != "" {
			return VoiceOutcome{Route: "local_pin", Provider: "none", Model: "local", Text: fmt.Sprintf("Для перезапуска TTS назовите код %s.", spacedDigits(spokenCode)), Valid: true}, true
		}
		return VoiceOutcome{Route: "local_pin", Provider: "none", Model: "local", Text: "Для перезапуска TTS назовите трёхзначный код из панели.", Valid: true}, true
	}

	if cfg.Servers.Enabled && isServerStatusPhrase(text) {
		if vctx.Guest {
			return VoiceOutcome{Route: "local_servers", Provider: "none", Model: "local", Text: "В гостевом режиме состояние серверов недоступно.", Valid: true}, true
		}
		reply, err := reg.Execute(ctx, "server_status", nil)
		if err != nil {
			return VoiceOutcome{Route: "local_servers", Provider: "none", Model: "local", Text: "Не удалось получить состояние серверов.", Valid: true}, true
		}
		return VoiceOutcome{Route: "local_servers", Provider: "none", Model: "local", Text: reply, Valid: true}, true
	}

	if cfg.Briefing.Enabled {
		if period, ok := ParseBriefingPhrase(text); ok {
			if vctx.Guest {
				return VoiceOutcome{Route: "local_briefing", Provider: "none", Model: "local", Text: "В гостевом режиме брифинг недоступен.", Valid: true}, true
			}
			reply, err := reg.Execute(ctx, "briefing", map[string]any{"period": period})
			if err != nil {
				return VoiceOutcome{Route: "local_briefing", Provider: "none", Model: "local", Text: "Не удалось подготовить брифинг.", Valid: true}, true
			}
			return VoiceOutcome{Route: "local_briefing", Provider: "none", Model: "local", Text: reply, Valid: true}, true
		}
	}

	if cfg.Notes.Enabled && st != nil {
		localNow := nowFn().In(resolveTimezone(cfg.Briefing.Timezone))
		if intent, ok := ParseNotesPhrase(text, localNow); ok {
			if vctx.Guest {
				return VoiceOutcome{Route: "local_notes", Provider: "none", Model: "local", Text: "В гостевом режиме личные заметки и списки недоступны.", Valid: true}, true
			}
			reply, err := reg.Execute(ctx, "notes", map[string]any{"intent": intent})
			if err != nil {
				return VoiceOutcome{Route: "local_notes", Provider: "none", Model: "local", Text: "Не удалось выполнить операцию с заметками.", Valid: true}, true
			}
			return VoiceOutcome{Route: "local_notes", Provider: "none", Model: "local", Text: reply, Valid: true}, true
		}
	}

	if cfg.Sounds.Enabled {
		if soundName, ok := ParseSoundPhrase(text); ok {
			reply, err := reg.Execute(ctx, "play_sound", map[string]any{"sound": soundName})
			if err != nil {
				if errors.Is(err, ErrSoundsUnconfigured) {
					return VoiceOutcome{Route: "local_sound", Provider: "none", Model: "local", Text: "Звуки не настроены.", Valid: true}, true
				}
				return VoiceOutcome{Route: "local_sound", Provider: "none", Model: "local", Text: "Не удалось воспроизвести сигнал.", Valid: true}, true
			}
			return VoiceOutcome{Route: "local_sound", Provider: "none", Model: "local", Text: reply, Valid: true}, true
		}
	}

	if cfg.Web.Enabled && web != nil {
		if rawURL, ok := ExtractURLFromPhrase(text); ok && isWebReadPhrase(text) {
			fctx, fcancel := webFetchBudget(ctx, cfg.Web.TimeoutMS)
			fetched, err := reg.Execute(fctx, "read_webpage", map[string]any{"url": rawURL})
			fcancel()
			if err != nil {
				switch {
				case errors.Is(err, ErrWebBlocked):
					return VoiceOutcome{Route: "local_web", Provider: "none", Model: "local", Text: "Этот адрес заблокирован правилами безопасности.", Valid: true}, true
				case errors.Is(err, ErrWebMIME):
					return VoiceOutcome{Route: "local_web", Provider: "none", Model: "local", Text: "Этот тип страницы не поддерживается для чтения.", Valid: true}, true
				case errors.Is(err, ErrWebCharset):
					return VoiceOutcome{Route: "local_web", Provider: "none", Model: "local", Text: "Кодировка страницы не поддерживается.", Valid: true}, true
				default:
					return VoiceOutcome{Route: "local_web", Provider: "none", Model: "local", Text: "Не удалось загрузить страницу.", Valid: true}, true
				}
			}
			title, body, _ := strings.Cut(fetched, "\n")
			page := WebPage{URL: rawURL, Title: title, Text: body}
			if vctx.Summarize != nil && ctx.Err() == nil {
				sys, usr := BuildWebSummaryPrompt(page)
				sum := vctx.Summarize(ctx, sys, usr)
				if sum.Valid && strings.TrimSpace(sum.Text) != "" {
					return VoiceOutcome{
						Route:        "local_web",
						Provider:     sum.Provider,
						Model:        sum.Model,
						Text:         sum.Text,
						HTTPStatus:   sum.HTTPStatus,
						PromptTokens: sum.PromptTokens,
						OutputTokens: sum.OutputTokens,
						Calls:        sum.Calls,
						Valid:        true,
					}, true
				}
			}
			fallback := page.Text
			if runes := []rune(fallback); len(runes) > 260 {
				fallback = string(runes[:260]) + "..."
			}
			return VoiceOutcome{Route: "local_web", Provider: "none", Model: "local", Text: fallback, Valid: true}, true
		}
	}

	if cfg.HomeAssistant.Enabled && ha != nil {
		if _, matched := ParseHAPhrase(text, cfg.HomeAssistant.Entities); matched {
			reply, err := reg.Execute(ctx, "home_assistant", map[string]any{"text": text})
			if err != nil && reply == "" {
				reply = "Не удалось выполнить команду умного дома."
			}
			return VoiceOutcome{Route: "local_ha", Provider: "none", Model: "local", Text: reply, Valid: true}, true
		}
	}

	return VoiceOutcome{}, false
}
