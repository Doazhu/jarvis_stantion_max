package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"jarvis-router/internal/options"
	"jarvis-router/internal/providers"
	"jarvis-router/internal/routing"
	"jarvis-router/internal/tools"
)

const (
	unavailable     = "Сейчас не удалось получить ответ. Попробуйте ещё раз."
	deepUnavailable = "Сейчас глубокий разбор недоступен. Попробуйте чуть позже."
	refused         = "Сервис отклонил запрос. Ответа у меня нет."
)

var (
	thinkRE    = routing.Think
	servicesRE = routing.Services
)

type voiceResult struct {
	skipMemory                                          bool
	beforeDictionary                                    string
	route, provider, model, issue                       string
	reply                                               modelResult
	valid, humor, matched, mirrored, fallback, stripped bool
	calls, status, firstStatus                          int
	failover                                            string
}

func (v voiceResult) metadata(start time.Time) string {
	s := v.reply.Text
	return fmt.Sprintf("route=%s provider=%s model=%s http_status=%d first_http_status=%d latency_ms=%d answer_chars=%d prompt_tokens=%d completion_tokens=%d api_calls=%d trigger_stripped=%t profanity_matched=%t mirror_active=%t profanity_fallback=%t answer_profanity=%t refusal_template=%t markdown=%t sensitive=%t valid=%t issue=%s failover=%s",
		v.route, v.provider, v.model, v.status, v.firstStatus, time.Since(start).Milliseconds(), utf8.RuneCountInString(s), v.reply.promptTokens, v.reply.outputTokens, v.calls, v.stripped, v.matched, v.mirrored, v.fallback, containsProfanity(s), refusalTemplate(s), strings.ContainsAny(s, "\x60*_#") || mdLink.MatchString(s) || webLink.MatchString(s) || emoji.MatchString(s), sensitiveRE.MatchString(s), v.valid, v.issue, v.failover)
}

func (c Config) primaryLimit(failover bool) time.Duration {
	s := c.PrimaryTimeoutS
	if failover && c.FailoverAfterS > 0 {
		s = min(s, c.FailoverAfterS)
	}
	return time.Duration(s) * time.Second
}

func failure(r providers.Result) string {
	switch {
	case r.Moderated:
		return "none"
	case r.Issue != "":
		return r.Issue
	case sanitizeVoice(r.Text) == "":
		return "no_speech"
	}
	return "none"
}

func (a *App) answer(ctx context.Context, question string, probe bool) voiceResult {
	cfg := a.current()
	ctx, cancel := context.WithTimeout(ctx, time.Duration(cfg.VoiceBudgetMS)*time.Millisecond)
	defer cancel()
	q, explicit := routing.StripThink(question)
	out := voiceResult{route: "local_reply", provider: "none", model: "local", stripped: explicit, issue: "none", failover: "none"}
	if q == "" || sensitiveRE.MatchString(q) {
		out.reply.Text = "Уточните, пожалуйста, вопрос."
		if explicit {
			out.reply.Text = "Над чем подумать?"
		}
		return out
	}
	profile, readErr := a.settings.Load()
	// On a cold invalid voice configuration protect the audience until a
	// valid file arrives. A warm load error preserves the last good policy.
	if readErr != nil && profile.Version == 0 {
		profile.Guest.Enabled = true
	}
	if !explicit && (profile.Greeting.Enabled || profile.Macros.Enabled) && !servicesRE.MatchString(question) {
		if line, ok := profile.Local(question); ok {
			out.route = "local_macro"
			out.reply.Text = line
			out.valid = true
			out.skipMemory = true
			return out
		}
	}
	if !explicit && !probe {
		if line, ok := smooth.Voice(ctx, q, stopMusic); ok {
			out.route = "tool_volume"
			out.reply.Text = line
			out.valid = true
			out.skipMemory = true
			return out
		}
	}
	if !explicit && !probe && a.tools != nil && a.tools.Active() {
		if res, handled := a.tools.HandleVoice(ctx, q, tools.VoiceContext{
			Guest: profile.Guest.Enabled,
			Summarize: func(sctx context.Context, system, user string) tools.SummaryResult {
				return a.summarizeForTool(sctx, cfg, profile, system, user)
			},
		}); handled {
			out.route = res.Route
			out.provider = res.Provider
			out.model = res.Model
			out.status = res.HTTPStatus
			out.firstStatus = res.HTTPStatus
			out.calls = res.Calls
			out.reply.promptTokens = res.PromptTokens
			out.reply.outputTokens = res.OutputTokens
			out.valid = res.Valid
			out.skipMemory = true
			out.reply.Text = spokenText(profile, sanitizeVoice(res.Text))
			if out.reply.Text == "" {
				out.reply.Text = unavailable
				out.valid = false
			}
			return out
		}
	}
	out.skipMemory = profile.Guest.Enabled
	turn := a.persona.turnForAudience(q, cfg.ProfanityStickyTurns, profile.Guest.Enabled)
	style := voiceStyle(profile, time.Now())
	if probe {
		turn.state.Openings = nil
		turn.state.Jokes = nil
		turn.state.Address = ""
	}
	out.matched = turn.matched
	out.mirrored = turn.mirror
	call := func(think, backup bool) providers.Result {
		out.route = "primary"
		out.provider = providers.Primary
		out.model = cfg.PrimaryModel
		deadline := cfg.primaryLimit(!probe && !backup)
		req := providers.Request{Question: q, Temperature: cfg.PrimaryTemperature, MaxTokens: cfg.PrimaryMaxTokens}
		if think {
			out.route = "think"
			out.provider = providers.Think
			out.model = cfg.ThinkModel
			deadline = time.Duration(cfg.VoiceBudgetMS) * time.Millisecond
			req.Temperature = cfg.ThinkTemperature
			req.MaxTokens = cfg.ThinkMaxTokens
			req.ReasoningEffort = cfg.ThinkReasoningEffort
		}
		if backup {
			out.provider = providers.Think
			out.model = cfg.ThinkModel
			req.ReasoningEffort = "none"
		}
		if a.client == nil {
			return providers.Result{Meta: providers.Meta{Issue: "unconfigured"}}
		}
		if ctx.Err() != nil {
			return providers.Result{Meta: providers.Meta{Issue: "timeout"}}
		}
		req.Model = out.model
		req.Provider = out.provider
		req.System = turn.prompt(out.route) + style
		sub, done := context.WithTimeout(ctx, deadline)
		defer done()
		out.calls++
		v := a.client.Complete(sub, req)
		if sub.Err() != nil {
			v.Issue = "timeout"
			v.Moderated = false
			v.Text = ""
		}
		out.status = v.HTTP
		if out.calls == 1 {
			out.firstStatus = v.HTTP
		}
		out.reply.promptTokens += v.Input
		out.reply.outputTokens += v.Output
		if v.Issue == "" && refusalTemplate(sanitizeVoice(v.Text)) {
			v.Text = ""
			v.Moderated = true
			v.Issue = "moderation"
		}
		return v
	}
	direct := explicit || (out.matched && cfg.RouteProfanityToThink)
	res := call(direct, false)
	if !direct && out.matched && cfg.ProfanityFallbackToThink && res.Moderated && ctx.Err() == nil {
		out.fallback = true
		res = call(true, false)
	} else if !direct && !probe && cfg.FailoverAfterS > 0 && a.client != nil && ctx.Err() == nil {
		if out.failover = failure(res); out.failover != "none" {
			res = call(false, true)
		}
	}
	if res.Issue == "" && !res.Moderated && ctx.Err() == nil {
		if text := sanitizeVoice(res.Text); text != "" {
			if profile.Guest.Enabled && containsProfanity(text) {
				out.reply.Text = "Для гостевого режима этот ответ не подходит."
				out.issue = "guest_filter"
				return out
			}
			out.beforeDictionary = text
			out.reply.Text = spokenText(profile, text)
			out.valid = true
			out.humor = jokeRE.MatchString(q) || (!turn.mirror && out.route == "primary" && (turn.hint == 1 || turn.hint == 5))
			return out
		}
	}
	out.issue = res.Issue
	if out.issue == "" {
		out.issue = "no_speech"
	}
	switch {
	case res.Moderated:
		out.reply.Text = refused
	case res.HTTP == 429:
		out.reply.Text = "Сервис ограничил число запросов. Попробуйте позже."
	case strings.HasSuffix(res.Issue, "timeout") || ctx.Err() != nil:
		out.reply.Text = "Сервис не успел ответить. Попробуйте позже."
	case out.route == "think":
		out.reply.Text = deepUnavailable
	default:
		out.reply.Text = unavailable
	}
	return out
}
func (a *App) summarizeForTool(ctx context.Context, cfg Config, profile options.Config, system, user string) tools.SummaryResult {
	out := tools.SummaryResult{Provider: providers.Primary, Model: cfg.PrimaryModel}
	if a.client == nil || ctx.Err() != nil {
		return out
	}
	req := providers.Request{
		Provider:    providers.Primary,
		Model:       cfg.PrimaryModel,
		System:      system,
		Question:    user,
		Temperature: cfg.PrimaryTemperature,
		MaxTokens:   cfg.PrimaryMaxTokens,
	}
	ask := func(limit time.Duration) providers.Result {
		sub, done := context.WithTimeout(ctx, limit)
		defer done()
		out.Calls++
		v := a.client.Complete(sub, req)
		if sub.Err() != nil {
			v = providers.Result{Meta: providers.Meta{HTTP: v.HTTP, Issue: "timeout"}, Input: v.Input, Output: v.Output}
		}
		out.HTTPStatus = v.HTTP
		out.PromptTokens += v.Input
		out.OutputTokens += v.Output
		return v
	}
	v := ask(cfg.primaryLimit(true))
	if cfg.FailoverAfterS > 0 && failure(v) != "none" && ctx.Err() == nil {
		req.Provider, req.Model, req.ReasoningEffort = providers.Think, cfg.ThinkModel, "none"
		out.Provider, out.Model = req.Provider, req.Model
		v = ask(cfg.primaryLimit(false))
	}
	if v.Issue != "" || v.Moderated {
		return out
	}
	text := sanitizeVoice(v.Text)
	if text == "" || refusalTemplate(text) {
		return out
	}
	if profile.Guest.Enabled && containsProfanity(text) {
		out.Text = "Для гостевого режима этот ответ не подходит."
		return out
	}
	out.Text = text
	out.Valid = true
	return out
}
func (a *App) chatRoute(w http.ResponseWriter, r *http.Request, messages []any, stream bool) {
	start := time.Now()
	v := a.answer(r.Context(), lastUser(messages), false)
	log.Print(v.metadata(start))
	m := metricEntry{Kind: v.route, Model: v.model, TotalMS: time.Since(start).Milliseconds(), PTok: v.reply.promptTokens, CTok: v.reply.outputTokens}
	if !v.valid && v.calls > 0 {
		m.Err = "upstream_error"
	}
	a.metrics.Record(m)
	if r.Context().Err() != nil {
		return
	}
	if err := writeReply(w, stream, v.model, v.reply); err != nil || !v.valid || v.skipMemory {
		return
	}
	if err := a.persona.record(v.beforeDictionary, v.humor); err != nil {
		log.Print("state_saved=false")
	}
}

// No playback, state writes, text output or history transmission.
func (a *App) probe(mode string) bool {
	var q string
	switch mode {
	case "primary":
		q = "Сколько минут в одном часе? Одно короткое предложение."
	case "think":
		q = "Подумай, как отличить в Go массив от среза? Ответь одной фразой."
	default:
		return false
	}
	start := time.Now()
	v := a.answer(context.Background(), q, true)
	fmt.Println(v.metadata(start))
	return v.valid && v.route == mode && v.calls == 1 && v.status == 200
}
