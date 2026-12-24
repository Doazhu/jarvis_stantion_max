package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	MarkerLocalExec  = "JARVIS_LOCAL_EXEC"
	MarkerClassifier = "JARVIS_CLASSIFIER"
)

func (a *App) handleChat(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20)).Decode(&body); err != nil {
		http.Error(w, `{"error":{"message":"bad request"}}`, http.StatusBadRequest)
		return
	}
	messages, _ := body["messages"].([]any)
	if len(messages) == 0 {
		http.Error(w, `{"error":{"message":"messages required"}}`, http.StatusBadRequest)
		return
	}
	system := firstSystem(messages)
	stream, _ := body["stream"].(bool)
	switch {
	case strings.Contains(system, MarkerLocalExec) || spotifyAction(lastUser(messages)) != 0:
		a.localExec(w, r, lastUser(messages), stream)
	case strings.Contains(system, MarkerClassifier):
		writeReply(w, stream, "local", modelResult{Text: localClassification(lastUser(messages))})
	default:
		a.chatRoute(w, r, messages, stream)
	}
}

func firstSystem(messages []any) string {
	for _, m := range messages {
		msg, _ := m.(map[string]any)
		if msg["role"] == "system" {
			if c, ok := msg["content"].(string); ok {
				return c
			}
		}
	}
	return ""
}

func lastUser(messages []any) string {
	for i := len(messages) - 1; i >= 0; i-- {
		m, _ := messages[i].(map[string]any)
		if m["role"] == "user" {
			if s, ok := m["content"].(string); ok {
				return s
			}
		}
	}
	return ""
}

// Defensive compatibility for a request from an old policy during SIGHUP.
// The live policy does not need an LLM classifier.
func localClassification(text string) string {
	if !thinkRE.MatchString(text) && servicesRE.MatchString(text) && spotifyAction(text) == 0 {
		return `{"route":"yandex"}`
	}
	return `{"route":"llm"}`
}

type modelResult struct {
	Text                       string `json:"content"`
	promptTokens, outputTokens int
}

func (a *App) recordRoute(start time.Time, route, model, answer string, pt, ct int, failed bool) {
	elapsed := time.Since(start).Milliseconds()
	row := metricEntry{Kind: route, Model: model, TotalMS: elapsed, PTok: pt, CTok: ct}
	if failed {
		row.Err = "upstream_error"
	}
	a.metrics.Record(row)
	log.Printf("route=%s provider=none model=local http_status=200 api_calls=0 latency_ms=%d answer_chars=%d profanity_matched=false profanity_fallback=false", route, elapsed, utf8.RuneCountInString(answer))
}

// A single, complete answer for JSON and SSE alike. No intermediate model
// output or routing decision is ever passed to the speaker.
func writeReply(w http.ResponseWriter, stream bool, model string, result modelResult) error {
	now := time.Now()
	id := fmt.Sprintf("jarvis-%d", now.UnixMilli())
	msg := map[string]any{"role": "assistant", "content": result.Text}
	finish := "stop"

	if stream {
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		for i, delta := range []map[string]any{msg, {}} {
			var reason any
			if i == 1 {
				reason = finish
			}
			chunk, _ := json.Marshal(map[string]any{"id": id, "object": "chat.completion.chunk", "created": now.Unix(), "model": model,
				"choices": []any{map[string]any{"index": 0, "delta": delta, "finish_reason": reason}}})
			if _, err := fmt.Fprintf(w, "data: %s\n\n", chunk); err != nil {
				return err
			}
		}
		_, err := fmt.Fprint(w, "data: [DONE]\n\n")
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		return err
	}
	w.Header().Set("Content-Type", "application/json")
	resp := map[string]any{"id": id, "created": now.Unix(), "object": "chat.completion", "model": model,
		"choices": []any{map[string]any{"index": 0, "message": msg, "finish_reason": finish}}}
	if result.promptTokens+result.outputTokens > 0 {
		resp["usage"] = map[string]int{"prompt_tokens": result.promptTokens, "completion_tokens": result.outputTokens, "total_tokens": result.promptTokens + result.outputTokens}
	}
	return json.NewEncoder(w).Encode(resp)
}
