package providers

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
)

func TestProviderContract(t *testing.T) {
	for _, p := range []string{Primary, Think} {
		n := 0
		want := Request{Provider: p, Model: GigaLite, System: "Роль", Question: "Запрос", Temperature: 0.7, MaxTokens: 220}
		if p == Think {
			want.Model = DeepModel
			want.ReasoningEffort = "none"
			want.Temperature = 0.35
			want.MaxTokens = 500
		}
		c := dummy(func(r *http.Request) (*http.Response, error) {
			if r.URL.String() == OAuthURL {
				if p == Think {
					t.Fatal("Polza called OAuth")
				}
				return reply(200, `{"access_token":"secret-test"}`)
			}
			n++
			base, key := GigaURL, "secret-test"
			if p == Think {
				base, key = PolzaURL, "opaque"
			}
			if r.URL.String() != base+"/chat/completions" || r.Header.Get("Authorization") != "Bearer "+key || r.Method != "POST" {
				t.Fatal("wrong endpoint")
			}
			var v completion
			if json.NewDecoder(r.Body).Decode(&v) != nil || len(v.Messages) != 2 || v.Messages[0].Role != "system" || v.Messages[1].Content != want.Question || v.Stream || v.Model != want.Model || v.Temp != want.Temperature || v.Max != want.MaxTokens {
				t.Fatal("invalid body")
			}
			if p == Think && (v.Reasoning == nil || v.Reasoning.Effort != "none") || p == Primary && v.Reasoning != nil {
				t.Fatal("reasoning option")
			}
			return reply(200, `{"choices":[{"message":{"content":"Хорошо.","reasoning_content":"private"},"finish_reason":"stop"}],"usage":{"prompt_tokens":12,"completion_tokens":9}}`)
		})
		r := c.Complete(context.Background(), want)
		if r.Text != "Хорошо." || r.HTTP != 200 || r.Issue != "" || r.Input != 12 || r.Output != 9 || n != 1 {
			t.Fatal("parse", r.Meta)
		}
		for _, wrong := range []string{"claude-haiku-4-5", "gpt-5.4", "relace/prime", "anything"} {
			want.Model = wrong
			if c.Complete(context.Background(), want).Issue != "rejected" || n != 1 {
				t.Fatal("model bypass")
			}
		}
	}
}
func TestProviderRejects(t *testing.T) {
	for _, tc := range []struct {
		code        int
		body, issue string
		mod         bool
	}{
		{200, `{"choices":[{"finish_reason":"blacklist","message":{"content":"blocked"}}]}`, "moderation", true},
		{200, `{"choices":[{"message":{"refusal":"moderated"}}]}`, "moderation", true},
		{403, `{"error":{"code":"content_filter"}}`, "moderation", true},
		{403, `{"error":{"code":"access_denied"}}`, "http_error", false},
		{200, `{"choices":[{"message":{"content":"opaque"}}]}`, "no_speech", false},
		{400, "private", "http_error", false}, {500, "private", "http_error", false}, {429, "private", "rate_limited", false}, {200, "private", "invalid_response", false},
	} {
		c := dummy(func(r *http.Request) (*http.Response, error) {
			if r.URL.String() == OAuthURL {
				return reply(200, `{"access_token":"opaque-test"}`)
			}
			return reply(tc.code, tc.body)
		})
		out := c.Complete(context.Background(), Request{Provider: Primary, Model: GigaLite, System: "Роль", Question: "Проверка", MaxTokens: 220})
		if out.Moderated != tc.mod || out.Text != "" || out.Issue != tc.issue {
			t.Fatal("unexpected response", tc.code, out.Meta)
		}
	}
}
