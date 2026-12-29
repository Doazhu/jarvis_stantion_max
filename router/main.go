package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime/debug"
	"time"

	"jarvis-router/internal/options"
	"jarvis-router/internal/providers"
	"jarvis-router/internal/tools"
	"jarvis-router/internal/volume"
)

const stationDir = "/data/jarvis"

type Config struct {
	Listen                   string  `json:"listen"`
	DataDir                  string  `json:"data_dir"`
	PersonaDir               string  `json:"persona_dir"`
	PrimaryModel             string  `json:"primary_model"`
	ThinkModel               string  `json:"think_model"`
	PrimaryTimeoutS          int     `json:"primary_timeout_s"`
	VoiceBudgetMS            int     `json:"voice_budget_ms"`
	PrimaryTemperature       float64 `json:"primary_temperature"`
	PrimaryMaxTokens         int     `json:"primary_max_tokens"`
	ThinkTemperature         float64 `json:"think_temperature"`
	ThinkMaxTokens           int     `json:"think_max_tokens"`
	ThinkReasoningEffort     string  `json:"think_reasoning_effort"`
	ProfanityStickyTurns     int     `json:"profanity_sticky_turns"`
	RouteProfanityToThink    bool    `json:"route_profanity_to_think"`
	ProfanityFallbackToThink bool    `json:"profanity_fallback_to_think"`
	FailoverAfterS           int     `json:"failover_after_s"`
	MetricsEnabled           bool    `json:"metrics_enabled"`
	StatusToken              string  `json:"status_token,omitempty"`
	SpotifyEnabled           bool    `json:"spotify_enabled"`
}
type chatProvider interface {
	Complete(context.Context, providers.Request) providers.Result
}
type App struct {
	policy     currentConfig
	configFile string
	settings   *options.Store
	cfg        Config
	persona    *personaStore
	metrics    *Metrics
	client     chatProvider
	tools      *tools.Runtime
	started    time.Time
}

func defaults() Config {
	return Config{Listen: "127.0.0.1:8090", DataDir: stationDir, PersonaDir: stationDir + "/persona",
		PrimaryModel: providers.GigaLite, ThinkModel: providers.DeepModel,
		PrimaryTimeoutS: 10, VoiceBudgetMS: 45000, PrimaryTemperature: 0.7, PrimaryMaxTokens: 220,
		ThinkTemperature: 0.35, ThinkMaxTokens: 500, ThinkReasoningEffort: "none", ProfanityFallbackToThink: true, FailoverAfterS: 3,
		MetricsEnabled: true, SpotifyEnabled: true}
}
func loadConfig(path string) (Config, error) {
	cfg := defaults()
	data, err := os.ReadFile(path)
	if err != nil {
		return cfg, err
	}
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return cfg, errors.New("config_invalid")
	}
	if err = json.Unmarshal(trimmed, &cfg); err != nil {
		return cfg, err
	}
	if cfg.Listen != "127.0.0.1:8090" || !providers.ValidModel(providers.Primary, cfg.PrimaryModel) ||
		!providers.ValidModel(providers.Think, cfg.ThinkModel) || !providers.ValidEffort(cfg.ThinkReasoningEffort) ||
		cfg.PrimaryMaxTokens < 1 || cfg.PrimaryMaxTokens > 4096 || cfg.ThinkMaxTokens < 1 || cfg.ThinkMaxTokens > 4096 ||
		cfg.PrimaryTemperature <= 0 || cfg.PrimaryTemperature > 2 || cfg.ThinkTemperature < 0 || cfg.ThinkTemperature > 2 ||
		cfg.VoiceBudgetMS < 100 || cfg.VoiceBudgetMS > 45000 || cfg.PrimaryTimeoutS < 1 || cfg.PrimaryTimeoutS > 45 ||
		cfg.FailoverAfterS < 0 || cfg.FailoverAfterS > 45 || cfg.ProfanityStickyTurns < 0 || cfg.ProfanityStickyTurns > 100 {
		return cfg, errors.New("config_invalid")
	}
	if d := os.Getenv("JARVIS_PERSONA_DIR"); d != "" {
		cfg.PersonaDir = d
	}
	if cfg.PersonaDir == "" {
		cfg.PersonaDir = filepath.Join(cfg.DataDir, "persona")
	}
	return cfg, nil
}
func (a *App) mux() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/chat/completions", a.handleChat)
	mux.HandleFunc("GET /v1/models", a.handleModels)
	mux.HandleFunc("GET /status", a.handleStatus)
	mux.HandleFunc("GET /healthz", a.health)
	return mux
}

// Soft Go runtime budget only. Respect overrides supplied by the operator.
func tuneRuntime() {
	if _, set := os.LookupEnv("GOMEMLIMIT"); !set {
		debug.SetMemoryLimit(48 << 20)
	}
	if _, set := os.LookupEnv("GOGC"); !set {
		debug.SetGCPercent(100)
	}
}
func main() {
	tuneRuntime()
	path := flag.String("config", stationDir+"/router.json", "конфигурация роутера")
	check := flag.Bool("check", false, "проверка без генерации")
	prepare := flag.Bool("prepare", false, "собрать конфигурацию из копий в ../orig без доступа к сети")
	probe := flag.String("probe", "", "одиночная проверка primary/think без озвучки и записи состояния")
	ca := flag.String("ca", stationDir+"/certs/russian_trusted_root_ca.pem", "проверяемый PEM НУЦ")
	selection := flag.String("primary", "", "выбранная владельцем модель из каталога, только для -prepare")
	render := flag.String("render-default", "", "подготовить копию правил с default_route llm или yandex")
	custom := flag.String("options", "", "validate | save | status | set <feature> on|off — локально, без обращений к моделям")
	flag.Parse()
	if *custom != "" {
		if e := optionsCommand(options.Dir, options.BuildScope(), *custom, flag.Args(), os.Stdin, os.Stdout); e != nil {
			fmt.Fprintln(os.Stderr, "options_valid=false operation_failed=true")
			os.Exit(1)
		}
		return
	}
	if *render != "" {
		if err := renderDefault(*render); err != nil {
			log.Fatal("render=false")
		}
		return
	}
	if *prepare {
		if err := prepareCopies(*selection); err != nil {
			log.Fatal("prepare=false")
		}
		return
	}
	cfg, err := loadConfig(*path)
	if err != nil {
		log.Fatal("config_valid=false")
	}
	app := &App{configFile: *path, cfg: cfg, started: time.Now(), persona: newPersonaStore(cfg.PersonaDir)}
	loaded := app.persona.readFiles()
	client, err := providers.New(stationDir+"/secrets.env", *ca)
	if err == nil {
		app.client = client
		defer client.Close()
	}
	if *check {
		fmt.Printf("persona_disk=%t credentials_and_ca=%t primary=%s think=%s budget_ms=%d\n", loaded, err == nil, cfg.PrimaryModel, cfg.ThinkModel, cfg.VoiceBudgetMS)
		if !loaded || err != nil {
			os.Exit(1)
		}
		return
	}
	if *probe != "" {
		if err != nil || !loaded || !app.probe(*probe) {
			os.Exit(2)
		}
		return
	}
	// No upstream configuration error is allowed to break the local player.
	useBoundedLog(cfg.DataDir)
	app.metrics = NewMetrics(cfg)
	// Only the specifically approved voice build reads additional settings.
	if scope := options.BuildScope(); scope != options.Green {
		app.settings = options.New(options.Dir, scope)
		_, _ = app.settings.Load() // prime the last good policy before the first turn
	}
	app.tools = tools.Load(filepath.Join(cfg.DataDir, "tools.json"))
	smooth = volume.New(options.Dir+"/smooth-audio.json", volume.NewBinder())
	app.tools.UseDucker(smooth)
	defer app.tools.Close()
	app.privateControl()
	srv := &http.Server{Addr: cfg.Listen, Handler: app.mux(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 8 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 64 << 10, WriteTimeout: 52 * time.Second, ErrorLog: log.New(io.Discard, "", 0)}
	log.Printf("jarvis-router persona_disk=%t providers_ready=%t primary=%s think=%s voice_budget_ms=%d", loaded, app.client != nil, cfg.PrimaryModel, cfg.ThinkModel, cfg.VoiceBudgetMS)
	if err := srv.ListenAndServe(); err != nil {
		log.Fatal("listen_failed")
	}
}
