package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func fakeMCPServer(t *testing.T, wantToken string, sse bool, delay time.Duration, bigBody bool) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if delay > 0 {
			select {
			case <-time.After(delay):
			case <-r.Context().Done():
				return
			}
		}
		if wantToken != "" && r.Header.Get("Authorization") != "Bearer "+wantToken {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var req struct {
			ID     int64          `json:"id"`
			Method string         `json:"method"`
			Params map[string]any `json:"params"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.Header().Set("Mcp-Session-Id", "sess-1")
		var result any
		switch req.Method {
		case "initialize":
			result = map[string]any{"protocolVersion": "2025-03-26"}
		case "tools/list":
			result = map[string]any{"tools": []map[string]any{
				{"name": "weather_now"},
				{"name": "dangerous_exec"},
			}}
		case "tools/call":
			text := "Ясно, 20 градусов."
			if bigBody {
				text = strings.Repeat("x", 4096)
			}
			result = map[string]any{"content": []map[string]any{{"type": "text", "text": text}}}
		default:
			w.WriteHeader(http.StatusNotFound)
			return
		}
		resp, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": result})
		if sse {
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = w.Write([]byte("event: message\ndata: " + string(resp) + "\n\n"))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(resp)
	}))
}

func TestRegistryAllowlistTokenSSEAndRace(t *testing.T) {
	tokFile := filepath.Join(t.TempDir(), "mcp.tok")
	if err := os.WriteFile(tokFile, []byte("secret-mcp-token\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, sse := range []bool{false, true} {
		srv := fakeMCPServer(t, "secret-mcp-token", sse, 0, false)
		reg, err := NewRegistry([]ServerConfig{{
			Name:         "weather",
			URL:          srv.URL,
			TokenFile:    tokFile,
			TimeoutMS:    1500,
			MaxBytes:     2048,
			MaxDepth:     2,
			AllowedTools: []string{"weather_now"},
		}}, srv.Client().Transport)
		if err != nil {
			srv.Close()
			t.Fatal(err)
		}
		ctx := context.Background()
		list, err := reg.ListAllowed(ctx, "weather")
		if err != nil || len(list) != 1 || list[0] != "weather_now" {
			srv.Close()
			t.Fatalf("list=%v err=%v", list, err)
		}
		if _, err = reg.Call(ctx, "weather", "dangerous_exec", nil); !errors.Is(err, ErrToolNotAllowed) {
			srv.Close()
			t.Fatalf("expected not allowed, got %v", err)
		}
		if _, err = reg.Call(WithDepth(ctx, 2), "weather", "weather_now", nil); !errors.Is(err, ErrDepthExceeded) {
			srv.Close()
			t.Fatalf("expected depth exceeded, got %v", err)
		}
		var wg sync.WaitGroup
		for i := 0; i < 6; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				got, err := reg.Call(ctx, "weather", "weather_now", map[string]any{"city": "moscow"})
				if err != nil || !strings.Contains(got, "20 градусов") {
					t.Errorf("got=%q err=%v", got, err)
				}
			}()
		}
		wg.Wait()
		st := reg.Status()
		if len(st) != 1 || !st[0].OK || st[0].Tools != 1 {
			srv.Close()
			t.Fatalf("status=%+v", st)
		}
		srv.Close()
	}
}

func TestRegistryTimeoutSizeAndRedirectBlocked(t *testing.T) {
	slow := fakeMCPServer(t, "", false, 300*time.Millisecond, false)
	defer slow.Close()
	regSlow, err := NewRegistry([]ServerConfig{{
		Name:         "slow",
		URL:          slow.URL,
		TimeoutMS:    100,
		AllowedTools: []string{"weather_now"},
	}}, slow.Client().Transport)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = regSlow.Call(context.Background(), "slow", "weather_now", nil); err == nil {
		t.Fatal("expected timeout")
	}

	big := fakeMCPServer(t, "", false, 0, true)
	defer big.Close()
	regBig, err := NewRegistry([]ServerConfig{{
		Name:         "big",
		URL:          big.URL,
		MaxBytes:     512,
		AllowedTools: []string{"weather_now"},
	}}, big.Client().Transport)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = regBig.Call(context.Background(), "big", "weather_now", nil); !errors.Is(err, ErrResponseTooBig) {
		t.Fatalf("expected too big, got %v", err)
	}

	redir := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://example.com/", http.StatusFound)
	}))
	defer redir.Close()
	regRedir, err := NewRegistry([]ServerConfig{{
		Name:         "redir",
		URL:          redir.URL,
		AllowedTools: []string{"weather_now"},
	}}, redir.Client().Transport)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = regRedir.Call(context.Background(), "redir", "weather_now", nil); err == nil {
		t.Fatal("expected redirect blocked")
	}
}
