package main

import (
	"bytes"
	"context"
	"encoding/json"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLocalBeforeAnything(t *testing.T) {
	a, seen := makeApp(t)
	// Fail immediately on any access to a model or the persona files.
	a.persona = nil
	prev := log.Writer()
	var logs bytes.Buffer
	log.SetOutput(&logs)
	defer log.SetOutput(prev)
	commands := []string{"включи ди-джея", "дневной плейлист", "включи любимые треки", "стоп", "дальше", "назад", "громче", "тише"}
	for i, phrase := range commands {
		p := payload(MarkerLocalExec+" "+MarkerClassifier, phrase, i%2 == 1)
		p["tools"] = []any{map[string]any{"type": "function"}}
		b, _ := json.Marshal(p)
		w := httptest.NewRecorder()
		// The real path runs up to the process boundary. Never touch a player.
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		req := httptest.NewRequestWithContext(ctx, http.MethodPost, "/v1/chat/completions", bytes.NewReader(b))
		a.handleChat(w, req)
		if w.Code != 200 || !strings.Contains(w.Body.String(), `"model":"local"`) {
			t.Fatal(i)
		}
		want := i + 1
		if want >= blend {
			want++
		}
		if i < 6 && (spotifyAction(phrase) != want || !strings.Contains(w.Body.String(), "Spotify")) {
			t.Fatal("wrong playback handler", i)
		}
	}
	if len(*seen) != 0 || strings.Count(logs.String(), "route=local_exec ") != len(commands) {
		t.Fatal("LLM reached")
	}
	t.Logf("local_exec=%d upstream_calls=%d", len(commands), len(*seen))
}
