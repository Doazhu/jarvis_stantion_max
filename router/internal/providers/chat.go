package providers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"unicode/utf8"
)

const (
	Primary = "gigachat"
	Think   = "polza"
)

type Request struct {
	Provider, Model  string
	System, Question string
	Temperature      float64
	MaxTokens        int
	ReasoningEffort  string
}
type Result struct {
	Meta
	Text          string
	Input, Output int
	Moderated     bool
}

func ValidEffort(s string) bool {
	switch s {
	case "", "none", "low", "medium", "high":
		return true
	}
	return false
}
func ValidModel(p, m string) bool {
	return (p == Primary && (m == GigaLite || m == "GigaChat-2-Pro" || m == "GigaChat-2-Max")) || (p == Think && m == DeepModel)
}

type message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}
type completion struct {
	Model     string    `json:"model"`
	Messages  []message `json:"messages"`
	Max       int       `json:"max_tokens"`
	Temp      float64   `json:"temperature"`
	Stream    bool      `json:"stream"`
	Reasoning *struct {
		Effort string `json:"effort"`
	} `json:"reasoning,omitempty"`
}
type response struct {
	Choices []struct {
		Finish  string `json:"finish_reason"`
		Message struct {
			Content string `json:"content"`
			Refusal string `json:"refusal"`
		} `json:"message"`
	} `json:"choices"`
	Usage struct {
		Input  int `json:"prompt_tokens"`
		Output int `json:"completion_tokens"`
	} `json:"usage"`
}

func blocked(code string) bool {
	switch strings.ToLower(code) {
	case "blacklist", "content_filter", "content_filtered", "moderation", "moderation_blocked", "safety", "refusal", "content_policy_violation":
		return true
	}
	return false
}
func blockedError(b []byte) bool {
	var v struct {
		Code  string `json:"code"`
		Type  string `json:"type"`
		Error struct {
			Code string `json:"code"`
			Type string `json:"type"`
		} `json:"error"`
	}
	_ = json.Unmarshal(b, &v)
	return blocked(v.Code) || blocked(v.Type) || blocked(v.Error.Code) || blocked(v.Error.Type)
}
func (c *Client) leaks(s string) bool {
	c.mu.Lock()
	tok := c.token
	c.mu.Unlock()
	for _, v := range []string{c.auth.basic, c.auth.polza, tok} {
		if v != "" && strings.Contains(s, v) {
			return true
		}
	}
	return false
}
func (c *Client) Complete(ctx context.Context, r Request) Result {
	if !ValidModel(r.Provider, r.Model) || !ValidEffort(r.ReasoningEffort) || r.MaxTokens <= 0 || strings.TrimSpace(r.Question) == "" || c.leaks(r.Question) || c.leaks(r.System) {
		return Result{Meta: Meta{Issue: "rejected"}}
	}
	payload := completion{Model: r.Model, Messages: []message{{"system", r.System}, {"user", r.Question}}, Max: r.MaxTokens, Temp: r.Temperature}
	if r.Provider == Think && r.ReasoningEffort != "" {
		payload.Reasoning = &struct {
			Effort string `json:"effort"`
		}{r.ReasoningEffort}
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return Result{Meta: Meta{Issue: "envelope"}}
	}
	var b []byte
	var m Meta
	if r.Provider == Primary {
		b, m = c.requestGiga(ctx, "POST", "/chat/completions", body)
	} else {
		req, _ := http.NewRequestWithContext(ctx, "POST", PolzaURL+"/chat/completions", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+c.auth.polza)
		b, m = send(c.polza, req)
	}
	out := Result{Meta: m}
	if m.Issue != "" {
		if (m.HTTP == 400 || m.HTTP == 403 || m.HTTP == 422) && blockedError(b) {
			out.Moderated = true
			out.Issue = "moderation"
		}
		return out
	}
	var v response
	if !utf8.Valid(b) || json.Unmarshal(b, &v) != nil || len(v.Choices) == 0 {
		out.Issue = "invalid_response"
		if blockedError(b) {
			out.Moderated = true
			out.Issue = "moderation"
		}
		return out
	}
	out.Input = v.Usage.Input
	out.Output = v.Usage.Output
	first := v.Choices[0]
	if blocked(first.Finish) || strings.TrimSpace(first.Message.Refusal) != "" {
		out.Moderated = true
		out.Issue = "moderation"
		return out
	}
	switch first.Finish {
	case "", "stop", "length":
	default:
		out.Issue = "no_speech"
		return out
	}
	text := strings.TrimSpace(first.Message.Content)
	if text == "" || c.leaks(text) {
		out.Issue = "no_speech"
		return out
	}
	out.Text = text
	return out
}
