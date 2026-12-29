package main

import (
	"encoding/json"
	"testing"
	"time"
)

func TestMetricsAPI(t *testing.T) {
	a := signIn(t, func(q Request) Reply {
		if !allowed(q) {
			return outcome(errLimits)
		}
		switch q.Op {
		case "metrics":
			return done(sampleMetrics(q.Item, time.Now()))
		case "tools":
			return done(sampleTools(time.Now()))
		}
		return outcome(errLimits)
	})
	for query, want := range map[string]string{"": "1h", "?range=1h": "1h", "?range=24h": "24h"} {
		var v struct{ Data map[string]any }
		mustOK(t, json.Unmarshal(a.want(200, "GET", "/api/metrics"+query, nil), &v))
		n := map[string]float64{"1h": 120, "24h": 144}[want]
		tts := v.Data["tts"].(map[string]any)
		expect(t, v.Data["range"] == want && v.Data["points"] == n && float64(len(tts["count"].([]any))) == n)
	}
	for _, query := range []string{"?range=2h", "?range=1h&x=1", "?range=", "?x", "?range=1h&range=24h", "?range=%31h"} {
		a.want(400, "GET", "/api/metrics"+query, nil)
	}
	a.want(403, "GET", "/api/tools?range=1h", nil)
	a.want(403, "GET", "/api/metrics?", nil)
	a.want(200, "GET", "/api/tools", nil)
	a.cookie = nil
	a.want(401, "GET", "/api/metrics?range=1h", nil)
	a.want(401, "GET", "/api/metrics?range=2h", nil)
	a.want(401, "GET", "/api/tools", nil)
}
func TestAssets(t *testing.T) {
	a := signIn(t, func(Request) Reply { return done(true) })
	files, e := ui.ReadDir("web")
	mustOK(t, e)
	for _, f := range files {
		if f.Name() != "index.html" {
			a.want(200, "GET", "/"+f.Name(), nil)
		}
	}
	for _, p := range []string{"/index.html", "/web/app.js", "/web", "/none.js", "/.js", "/app.js/", "/web.go"} {
		a.want(404, "GET", p, nil)
	}
}
