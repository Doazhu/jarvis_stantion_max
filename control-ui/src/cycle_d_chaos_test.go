package main

import (
	"io"
	"math"
	"net/http"
	"strings"
	"testing"
	"time"
)

type cycleDTransport func(*http.Request) (*http.Response, error)

func (fn cycleDTransport) RoundTrip(r *http.Request) (*http.Response, error) { return fn(r) }

func TestCycleDProbeRecovery(t *testing.T) {
	old := nodeClient
	t.Cleanup(func() { nodeClient = old })
	var calls int
	nodeClient = &http.Client{Transport: cycleDTransport(func(*http.Request) (*http.Response, error) {
		calls++
		body := `{"ok":true}`
		if calls == 1 {
			body = `{"ok":`
		}
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	spec := nodeSpec{ID: "qa", Probe: nodeProbe{Type: "http", URL: "https://example.test/", TimeoutMS: 200}}
	cfg := nodeConfig{Nodes: []nodeSpec{spec}}
	k := probeKey(spec)
	p := &prober{cache: map[string]probeEntry{k: {until: time.Now().Add(-time.Second), view: nodeView{Status: "online", Reason: "health_only"}}}}
	start := time.Now()
	if got := p.collect(cfg)[spec.ID]; got.Status != "degraded" || got.Reason != "bad_payload" {
		t.Fatal("expired healthy cache escaped malformed sample")
	}
	entry := p.cache[k]
	entry.until = time.Now().Add(-time.Second)
	p.cache[k] = entry
	if got := p.collect(cfg)[spec.ID]; got.Status != "online" || got.Reason != "health_only" || calls != 2 {
		t.Fatal("valid replacement did not restore probe status")
	}
	t.Logf("probe_recovery_us=%d cache_expiry_injected=true", time.Since(start).Microseconds())
}

func TestCycleDClockRollback(t *testing.T) {
	h := newHistory()
	h.keep([]string{"station"})
	now := time.Unix(1_750_000_000, 0)
	h.node(now.Add(48*time.Hour), "station", true, nodeMetrics{CPU: new(99.0)})
	start := time.Now()
	h.node(now, "station", true, nodeMetrics{CPU: new(5.0)})
	series := historyView(h, "1h", now).Nodes["station"].CPU
	for _, value := range series[:len(series)-1] {
		if !math.IsNaN(value) {
			t.Fatal("future sample survived clock rollback")
		}
	}
	if series[len(series)-1] != 5 {
		t.Fatal("first sample after rollback not visible")
	}
	t.Logf("clock_rollback_recovery_us=%d", time.Since(start).Microseconds())
}
