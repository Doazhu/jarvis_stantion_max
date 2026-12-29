package main

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestNoBannedWords(t *testing.T) {
	status := 200
	routerTest(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(sampleTools(time.Now()))
	})
	h := hubTest(t, envTest(t))
	now := time.Now()
	h.recordLocal(now)
	h.recordStation(now)
	h.recordRemote(now)
	a := signIn(t, func(q Request) Reply {
		if q.Op == "board" || q.Op == "nodes" || q.Op == "frame" || q.Op == "display" {
			seed(h, healthyStation(), localEdge())
		}
		return h.handle(q)
	})
	check := func(name string, b []byte) {
		t.Helper()
		if m := bannedRx.Find(b); m != nil {
			t.Fatalf("%s: %s", name, m)
		}
	}
	for _, p := range []string{"session", "nodes", "metrics", "metrics?range=1h", "metrics?range=24h", "tools", "display/config", "display/frame"} {
		check(p, a.want(200, "GET", "/api/"+p, nil))
	}
	check("metrics", a.want(400, "GET", "/api/metrics?range=7d", nil))
	status = 404
	b := a.want(409, "GET", "/api/tools", nil)
	check("tools", b)
	expect(t, strings.Contains(string(b), "Нужен новый роутер"))
	for _, op := range []string{"board", "catalog", "events", "budget"} {
		check(op, a.want(200, "POST", "/api/run", packedCompact(object{"op": op})))
	}
	for _, k := range []string{"nodes", "display", "options", "language", "policy", "rules", "external", "voice", "persona-core"} {
		check(k, a.do("POST", "/api/run", "http://"+webAddr, packedCompact(object{"op": "read", "item": k})).Body.Bytes())
	}
	for _, mask := range []string{"*.go", "panel/*.go", "opt/*.go"} {
		files, e := filepath.Glob(mask)
		mustOK(t, e)
		expect(t, len(files) > 0)
		for _, f := range files {
			if strings.HasSuffix(f, "_test.go") {
				continue
			}
			b, e := os.ReadFile(f)
			mustOK(t, e)
			check(f, []byte(strings.ReplaceAll(string(b), "microphone=()", "")))
		}
	}
}
