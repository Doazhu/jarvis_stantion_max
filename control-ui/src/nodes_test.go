package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const nodeTestURL = "http://edge-02.local:9180/healthz"

func nodeTestConfig(url string, ms int) nodeConfig {
	c := defaultNodes()
	c.Nodes = append(c.Nodes, nodeSpec{"edge-02", "edge-02", "Доп. сервер 02", nodeAux, []string{"tts"}, "edge-02.local", nodeProbe{Type: "http", URL: url, TimeoutMS: ms}})
	return c
}
func nodeTestServer(t *testing.T, h http.HandlerFunc) string {
	s := httptest.NewServer(h)
	t.Cleanup(s.Close)
	return s.URL + "/healthz"
}
func nodeTestJSON(t *testing.T, v any) string {
	t.Helper()
	b, e := json.Marshal(v)
	mustOK(t, e)
	return string(b)
}
func nodeTestProbe(t *testing.T, url string, ms int) nodeView {
	t.Helper()
	var p prober
	v, ok := p.collect(nodeTestConfig(url, ms))["edge-02"]
	expect(t, ok)
	return v
}

func TestNodeDefaults(t *testing.T) {
	c, e := parseNodes([]byte(nodeTestJSON(t, defaultNodes())))
	mustOK(t, e)
	expect(t, nodeTestJSON(t, c) == nodeTestJSON(t, defaultNodes()))
	_, e = parseNodes([]byte(nodeTestJSON(t, nodeTestConfig(nodeTestURL, 1500))))
	mustOK(t, e)
}
func TestNodeValidation(t *testing.T) {
	for _, x := range []struct {
		name, path string
		edit       func(*nodeConfig)
	}{
		{"version", "version:", func(c *nodeConfig) { c.Version = 2 }},
		{"empty", "nodes:", func(c *nodeConfig) { c.Nodes = nil }},
		{"many", "nodes:", func(c *nodeConfig) {
			for i := range 6 {
				n := c.Nodes[2]
				n.ID = fmt.Sprintf("extra-%d", i)
				c.Nodes = append(c.Nodes, n)
			}
		}},
		{"id", "nodes[2].id:", func(c *nodeConfig) { c.Nodes[2].ID = "Edge" }},
		{"id newline", "nodes[2].id:", func(c *nodeConfig) { c.Nodes[2].ID = "edge\n" }},
		{"duplicate", "nodes[2].id:", func(c *nodeConfig) { c.Nodes[2].ID = "edge-01" }},
		{"name", "nodes[2].name:", func(c *nodeConfig) { c.Nodes[2].Name = "x" }},
		{"title empty", "nodes[2].title:", func(c *nodeConfig) { c.Nodes[2].Title = "" }},
		{"title long", "nodes[2].title:", func(c *nodeConfig) { c.Nodes[2].Title = strings.Repeat("я", 41) }},
		{"title control", "nodes[2].title:", func(c *nodeConfig) { c.Nodes[2].Title = "a\nb" }},
		{"title markup", "nodes[2].title:", func(c *nodeConfig) { c.Nodes[2].Title = "<b" }},
		{"kind", "nodes[2].kind:", func(c *nodeConfig) { c.Nodes[2].Kind = "other" }},
		{"role nil", "nodes[2].role:", func(c *nodeConfig) { c.Nodes[2].Role = nil }},
		{"role unknown", "nodes[2].role[0]:", func(c *nodeConfig) { c.Nodes[2].Role = []string{"root"} }},
		{"role repeated", "nodes[2].role[1]:", func(c *nodeConfig) { c.Nodes[2].Role = []string{"tts", "tts"} }},
		{"host", "nodes[2].host_label:", func(c *nodeConfig) { c.Nodes[2].HostLabel = "-x" }},
		{"two speakers", "nodes[2].kind:", func(c *nodeConfig) { c.Nodes[2].Kind = nodeSpeaker }},
		{"no speaker", "nodes:", func(c *nodeConfig) { c.Nodes = c.Nodes[1:] }},
		{"no aux", "nodes:", func(c *nodeConfig) { c.Nodes = c.Nodes[:1] }},
		{"speaker http", "nodes[0].probe.type:", func(c *nodeConfig) { c.Nodes[0].Probe = c.Nodes[2].Probe }},
		{"aux link", "nodes[2].probe.type:", func(c *nodeConfig) { c.Nodes[2].Probe = nodeProbe{Type: "link"} }},
		{"two local", "nodes[2].probe.type:", func(c *nodeConfig) { c.Nodes[2].Probe = nodeProbe{Type: "local"} }},
		{"local not first", "nodes[1].probe.type:", func(c *nodeConfig) { c.Nodes[1], c.Nodes[2] = c.Nodes[2], c.Nodes[1] }},
		{"probe unknown", "nodes[2].probe.type:", func(c *nodeConfig) { c.Nodes[2].Probe.Type = "exec" }},
		{"link url", "nodes[0].probe.url:", func(c *nodeConfig) { c.Nodes[0].Probe.URL = nodeTestURL }},
		{"local timeout", "nodes[1].probe.timeout_ms:", func(c *nodeConfig) { c.Nodes[1].Probe.TimeoutMS = 500 }},
		{"timeout low", "nodes[2].probe.timeout_ms:", func(c *nodeConfig) { c.Nodes[2].Probe.TimeoutMS = 299 }},
		{"timeout high", "nodes[2].probe.timeout_ms:", func(c *nodeConfig) { c.Nodes[2].Probe.TimeoutMS = 3001 }},
	} {
		t.Run(x.name, func(t *testing.T) {
			c := nodeTestConfig(nodeTestURL, 1500)
			x.edit(&c)
			_, e := parseNodes([]byte(nodeTestJSON(t, c)))
			var u userError
			if !errors.As(e, &u) || !strings.HasPrefix(e.Error(), x.path) {
				t.Fatalf("got %v, want %s", e, x.path)
			}
		})
	}
}
func TestNodeSchema(t *testing.T) {
	good := nodeTestJSON(t, nodeTestConfig(nodeTestURL, 1500))
	for _, x := range []struct{ old, next string }{
		{`"version":1`, `"version":1,"extra":true`},
		{`"version":1`, `"version":1,"version":1`},
		{`"version":1`, `"version":"1"`},
		{`"title":"Станция",`, ``},
		{`{"type":"link"}`, `{"type":"link","url":""}`},
		{`{"type":"local"}`, `{"type":"local","timeout_ms":0}`},
		{`"version":1,`, ``},
	} {
		s := strings.Replace(good, x.old, x.next, 1)
		expect(t, s != good)
		if _, e := parseNodes([]byte(s)); e == nil {
			t.Fatal(x.next)
		}
	}
	for _, s := range []string{"", "null", "[]", good + "{}"} {
		if _, e := parseNodes([]byte(s)); e == nil {
			t.Fatal(s)
		}
	}
}
func TestNodeProbeURL(t *testing.T) {
	for s, ok := range map[string]bool{
		nodeTestURL:                                   true,
		"https://a.b.lan:443/":                        true,
		"http://x.internal:80/a/b":                    true,
		"http://x.y.ts.net:80/a":                      true,
		"http://127.0.0.1:9180/healthz":               true,
		"http://[::1]:9180/healthz":                   true,
		"http://10." + "0.0.1:1/a":                    true,
		"http://172." + "16.0.1:1/a":                  true,
		"http://192." + "168.0.1:65535/a":             true,
		"http://100.64.0.1:1/a":                       true,
		"http://[fd00::1]:1/a":                        true,
		"http://[::ffff:10." + "0.0.1]:1/a":           true,
		"":                                            false,
		"ftp://x.local:1/a":                           false,
		"//x.local:1/a":                               false,
		"http:x.local:1/a":                            false,
		"http://x.local/a":                            false,
		"http://x.local:/a":                           false,
		"http://x.local:0/a":                          false,
		"http://x.local:65536/a":                      false,
		"http://u:p@x.local:1/a":                      false,
		"http://@x.local:1/a":                         false,
		"http://x.local:1/a?b":                        false,
		"http://x.local:1/a?":                         false,
		"http://x.local:1/a#b":                        false,
		"http://x.local:1/a#":                         false,
		"http://x.local:1":                            false,
		"http://x.local:1/a/../b":                     false,
		"http://x.local:1/%2e%2e/a":                   false,
		"http://x.local:1/" + strings.Repeat("a", 64): false,
		"http://localhost:1/a":                        false,
		"http://x.example:1/a":                        false,
		"http://local:1/a":                            false,
		"http://x.local.:1/a":                         false,
		"http://127.1:1/a":                            false,
		"http://2130706433:1/a":                       false,
		"http://203.0.113.5:1/a":                      false,
		"http://[2001:db8::1]:1/a":                    false,
		"http://172." + "32.0.1:1/a":                  false,
		"http://100.128.0.1:1/a":                      false,
		"http://169." + "254.0.1:1/a":                 false,
		"http://[fe80::1]:1/a":                        false,
		"http://[fe80::1%25en0]:1/a":                  false,
		"http://[::ffff:169." + "254.0.1]:1/a":        false,
		"http://[::ffff:203.0.113.5]:1/a":             false,
		"http://224.0.0.1:1/a":                        false,
		"http://[ff02::1]:1/a":                        false,
		"http://0.0.0.0:1/a":                          false,
		"http://[::]:1/a":                             false,
		"http://127.0.0.1:18181/a":                    false,
		"http://127.0.0.1:018181/a":                   false,
		"http://[::1]:18181/a":                        false,
		"http://[::ffff:127.0.0.1]:18181/a":           false,
		"http://192." + "168.0.1:18181/a":             true,
	} {
		_, e := parseNodes([]byte(nodeTestJSON(t, nodeTestConfig(s, 1500))))
		if (e == nil) != ok || (e != nil && !strings.HasPrefix(e.Error(), "nodes[2].probe.url:")) {
			t.Errorf("%q: %v", s, e)
		}
	}
}
func TestNodeDialGuard(t *testing.T) {
	for _, s := range []string{"169." + "254.0.1:80", "[fe80::1]:80", "203.0.113.5:80", "[2001:db8::1]:80", "[::ffff:203.0.113.5]:80", "224.0.0.1:80", "127.0.0.1:18181", "localhost:18181"} {
		c, e := nodeDialer.DialContext(t.Context(), "tcp", s)
		if c != nil {
			c.Close()
		}
		if !errors.Is(e, errNodeAddr) {
			t.Errorf("%s: %v", s, e)
		}
	}
	expect(t, nodeDialControl("tcp4", "0.0.0.0:80", nil) != nil && nodeDialControl("tcp6", "[::]:80", nil) != nil)
	expect(t, nodeDialControl("tcp4", "10."+"0.0.1:80", nil) == nil)
	expect(t, nodeClient.Transport.(*http.Transport).Proxy == nil)
	expect(t, !nodeAddrAllowed(netip.Addr{}))
	v := nodeTestProbe(t, "http://203.0.113.5:80/a", 1000)
	expect(t, v.Status == "offline" && v.Reason == "unreachable" && !strings.Contains(nodeTestJSON(t, v), "203.0"))
}
func TestProbeOutcomes(t *testing.T) {
	good := `{"status":"online","metrics":{},"services":[]}`
	for _, x := range []struct {
		name, kind, body string
		code             int
		status, reason   string
	}{
		{"contract", "application/json", good, 200, "online", ""},
		{"contract without type", "text/plain", good, 200, "online", ""},
		{"degraded", "application/json", `{"status":"degraded"}`, 200, "degraded", ""},
		{"service down", "application/json", `{"status":"online","services":[{"name":"a","health":"down"}]}`, 200, "degraded", ""},
		{"plain", "text/plain", "ok", 200, "online", "health_only"},
		{"no content", "", "", 204, "online", "health_only"},
		{"large plain", "text/html", strings.Repeat("<p>", nodeBodyLimit), 200, "online", "health_only"},
		{"unavailable", "application/json", good, 503, "degraded", "http_503"},
		{"plain ok", "application/json", `{"ok":true}`, 200, "online", "health_only"},
		{"plain status", "application/json", `{"status":"UP","version":"1"}`, 200, "online", "health_only"},
		{"plain failed", "application/json", `{"ok":false}`, 200, "degraded", "bad_payload"},
		{"plain conflict", "application/json", `{"status":"ok","ok":false}`, 200, "degraded", "bad_payload"},
		{"broken", "application/json", good[:20], 200, "degraded", "bad_payload"},
		{"broken text", "application/json", "oops", 200, "degraded", "bad_payload"},
		{"trailing", "application/json", good + "{}", 200, "degraded", "bad_payload"},
		{"foreign status", "application/json", `{"status":"hello"}`, 200, "degraded", "bad_payload"},
		{"wrong metrics", "application/json", `{"status":"online","metrics":[]}`, 200, "degraded", "bad_payload"},
		{"wrong services", "application/json", `{"status":"online","services":{}}`, 200, "degraded", "bad_payload"},
		{"large", "application/json", good + strings.Repeat(" ", nodeBodyLimit), 200, "degraded", "bad_payload"},
	} {
		t.Run(x.name, func(t *testing.T) {
			v := nodeTestProbe(t, nodeTestServer(t, func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", x.kind)
				w.WriteHeader(x.code)
				w.Write([]byte(x.body))
			}), 3000)
			if v.Status != x.status || v.Reason != x.reason || v.Latency == nil || v.SeenAt == 0 {
				t.Fatal(nodeTestJSON(t, v))
			}
		})
	}
}
func TestProbeRedirect(t *testing.T) {
	var hits atomic.Int32
	target := nodeTestServer(t, func(http.ResponseWriter, *http.Request) { hits.Add(1) })
	v := nodeTestProbe(t, nodeTestServer(t, func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, target, 302) }), 3000)
	expect(t, v.Status == "degraded" && v.Reason == "http_302" && hits.Load() == 0)
}
func TestProbeTimeoutAndRefusal(t *testing.T) {
	for _, partial := range []bool{false, true} {
		url := nodeTestServer(t, func(w http.ResponseWriter, r *http.Request) {
			if partial {
				w.Write([]byte("{"))
				w.(http.Flusher).Flush()
			}
			<-r.Context().Done()
		})
		c := nodeTestConfig(url, 300)
		for i := range 5 {
			n := c.Nodes[2]
			n.ID = fmt.Sprintf("extra-%d", i)
			c.Nodes = append(c.Nodes, n)
		}
		start := time.Now()
		var p prober
		all := p.collect(c)
		expect(t, len(all) == 6 && time.Since(start) < 1200*time.Millisecond)
		for _, v := range all {
			expect(t, v.Status == "offline" && v.Reason == "timeout" && v.SeenAt == 0 && v.Latency == nil)
		}
	}
	s := httptest.NewServer(http.NotFoundHandler())
	url := s.URL
	s.Close()
	v := nodeTestProbe(t, url+"/", 1000)
	expect(t, v.Status == "offline" && v.Reason == "unreachable" && v.SeenAt == 0 && v.Latency == nil)
}
func TestProbeCache(t *testing.T) {
	var hits atomic.Int32
	h := func(w http.ResponseWriter, r *http.Request) { hits.Add(1); w.Write([]byte("ok")) }
	first := httptest.NewServer(http.HandlerFunc(h))
	defer first.Close()
	var p prober
	c := nodeTestConfig(first.URL+"/a", 1000)
	p.collect(c)
	p.collect(c)
	expect(t, hits.Load() == 1)
	seen := p.cache[probeKey(c.Nodes[2])].view.SeenAt
	first.Close()
	for k, v := range p.cache {
		v.until = time.Time{}
		p.cache[k] = v
	}
	v := p.collect(c)["edge-02"]
	expect(t, v.Status == "offline" && seen > 0 && v.SeenAt == seen)
	p.collect(nodeTestConfig(nodeTestServer(t, h)+"/b", 1000))
	expect(t, hits.Load() == 2 && len(p.cache) == 1)
	expect(t, len(p.collect(defaultNodes())) == 0 && len(p.cache) == 0)
}
func TestProbePayload(t *testing.T) {
	rows := []string{`{"name":"ollama","pid":1,"port":11434,"health":"ok","latency_ms":3,"rss_mib":100,"uptime_s":5,"note":"foreign"}`, `{"name":"ollama"}`, `{"name":"<b>"}`, `7`, `{"name":"odd","pid":0,"port":70000,"health":"foreign","rss_mib":-1,"uptime_s":1e999}`}
	for i := range 20 {
		rows = append(rows, fmt.Sprintf(`{"name":"s%d","health":"ok"}`, i))
	}
	body := `{"status":"online","foreign":"foreign","metrics":{"cpu_pct":101,"temp_c":131,"temp_source":"foreign","ram_total_mib":-1,"ram_used_mib":1099511627776,"swap_free_mib":0,"load":"1","uptime_s":60,"disk_free_mib":10.5},"services":[` + strings.Join(rows, ",") + `]}`
	v := nodeTestProbe(t, nodeTestServer(t, func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(body)) }), 3000)
	s := nodeTestJSON(t, v)
	expect(t, v.Status == "degraded" && len(v.Services) == 16 && !strings.Contains(s, "foreign") && !strings.Contains(s, "<b>"))
	m := v.Metrics
	expect(t, m.CPU == nil && m.Temp == nil && m.TempSource == "" && m.RAMTotal == nil && m.RAMUsed == nil && m.Load == nil)
	expect(t, *m.SwapFree == 0 && *m.Uptime == 60 && *m.DiskFree == 10)
	a, b := v.Services[0], v.Services[1]
	expect(t, a.ID == "ollama" && *a.PID == 1 && *a.Port == 11434 && a.Health == "ok" && *a.Latency == 3 && *a.RSS == 100 && *a.Uptime == 5)
	expect(t, b.ID == "odd" && b.Health == "unknown" && b.PID == nil && b.Port == nil && b.RSS == nil && b.Uptime == nil)
}
func TestNodeBoard(t *testing.T) {
	cfg, e := parseNodes([]byte(nodeTestJSON(t, nodeTestConfig(nodeTestURL, 1500))))
	mustOK(t, e)
	station := json.RawMessage(`{"cpu":12.9,"mem":1048576,"total":2097152,"swap":0,"swapTotal":0,"temp":53.6,"disk":100,"diskTotal":200,"uptime":900,"load":1.2,"services":{"unknown":{"ok":false},"wake":{"pid":3,"rss":2048,"uptime":0,"http":200,"ok":true},"bridge":{"pid":2,"rss":1024,"uptime":5,"http":200,"ok":true,"ms":4}}}`)
	local := object{"cpu": nil, "uptime": 0, "temp": 31.5, "battery": true, "services": object{"ha": object{"pid": 0, "rss": 0, "uptime": 0, "http": 0, "ok": false}, "panel": object{"pid": 9, "rss": 1, "uptime": 4, "http": 0, "ok": true}}}
	v := boardNodes(cfg, station, true, 7, local, nil)
	expect(t, len(v) == 3 && v[0].ID == "station" && v[1].ID == "edge-01" && v[2].ID == "edge-02")
	expect(t, v[0].Status == "online" && *v[0].Latency == 7 && v[0].SeenAt > 0 && len(v[0].Services) == 2)
	m := v[0].Metrics
	expect(t, *m.CPU == 12.9 && *m.RAMUsed == 1024 && *m.RAMAvail == 1024 && *m.RAMTotal == 2048 && *m.SwapTotal == 0 && m.TempSource == "soc" && *m.DiskFree == 100)
	a, b := v[0].Services[0], v[0].Services[1]
	expect(t, a.ID == "bridge" && *a.Port == 8443 && *a.Latency == 4 && *a.RSS == 1 && *a.Code == 200 && b.ID == "wake" && *b.Uptime == 0 && b.Latency == nil)
	expect(t, v[1].Status == "degraded" && v[1].Metrics.TempSource == "battery" && v[1].Metrics.CPU == nil && v[1].Metrics.RAMTotal == nil && v[1].Metrics.Uptime == nil)
	d := v[1].Services[0]
	expect(t, d.ID == "ha" && d.PID == nil && d.Code == nil && d.RSS == nil && d.Uptime == nil && d.Health == "down" && v[1].Services[1].ID == "control-ui")
	expect(t, v[2].Status == "offline" && v[2].Reason == "no_data" && v[2].Title == "Доп. сервер 02")
	s := nodeTestJSON(t, v)
	expect(t, strings.Contains(s, `"cpu_pct":null`) && strings.Contains(s, `"services":[]`) && !strings.Contains(s, "9180") && !strings.Contains(s, "http://"))
	for _, w := range []string{"red" + "mi", "pho" + "ne", "теле" + "фон", "смарт" + "фон"} {
		expect(t, !strings.Contains(strings.ToLower(s), w))
	}
	v = boardNodes(cfg, station, false, 7, nil, map[string]nodeView{"edge-02": {ID: "evil", Status: "online"}})
	expect(t, v[0].Status == "offline" && v[0].Metrics.CPU == nil && v[0].Latency == nil && v[0].SeenAt == 0)
	expect(t, v[1].Status == "offline" && v[2].ID == "edge-02" && v[2].Status == "online" && v[2].Services != nil)
	expect(t, boardNodes(cfg, nil, true, 0, local, nil)[0].Reason == "bad_payload")
}
func TestNodeServiceMap(t *testing.T) {
	raw := object{}
	for _, s := range nodeServices {
		raw[s.key] = object{"pid": 2, "rss": 1024, "uptime": 1, "http": 0, "ok": true}
	}
	v := boardNodes(defaultNodes(), nil, false, 0, object{"uptime": 9, "services": raw}, nil)[1]
	var got []string
	for _, s := range v.Services {
		port := 0
		if s.Port != nil {
			port = *s.Port
		}
		got = append(got, fmt.Sprintf("%s|%s|%d", s.ID, s.Title, port))
	}
	want := "bridge|quasar-bridge|8443,router|jarvis-router|8090,wake|Wakeword|8780,agent|Агент панели|0,ha|Home Assistant|8123,ha-tunnel|Туннель HA|18090,piper|Piper|18095,piper-http|Piper HTTP|18095,tts-tunnel|Туннель TTS|18095,control-ui|Jarvis Control|18181,control-tunnel|Туннель панели|18097"
	expect(t, v.Status == "online" && strings.Join(got, ",") == want)
}
func TestProbeEdgeScript(t *testing.T) {
	python, e := exec.LookPath("python3")
	if e != nil {
		t.Skip("python3 not found")
	}
	script := "../edge/edge-probe.py"
	for _, a := range [][]string{{"--bind", "0.0.0.0:9180"}, {"--bind", "[::]:9180"}, {"--bind", ":9180"}, {"--bind", "0:9180"}, {"--service", "Bad:1"}, {"--service", "x:0"}} {
		expect(t, exec.CommandContext(t.Context(), python, append([]string{script}, a...)...).Run() != nil)
	}
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	mustOK(t, e)
	addr := l.Addr().String()
	mustOK(t, l.Close())
	live, e := net.Listen("tcp4", "127.0.0.1:0")
	mustOK(t, e)
	defer live.Close()
	port := live.Addr().(*net.TCPAddr).Port
	c := exec.Command(python, script, "--bind", addr, "--service", fmt.Sprintf("live:%d", port), "--service", "dead:1")
	mustOK(t, c.Start())
	defer func() { c.Process.Kill(); c.Wait() }()
	var v nodeView
	for range 50 {
		v = nodeTestProbe(t, "http://"+addr+"/healthz", 3000)
		if v.Status != "offline" {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Log(nodeTestJSON(t, v))
	expect(t, v.Status == "degraded" && v.Reason == "" && len(v.Services) == 2 && v.Services[0].Health == "ok" && v.Services[1].Health == "down" && v.Metrics.DiskTotal != nil)
	for _, x := range []struct {
		method, path string
		code         int
	}{{"GET", "/", 404}, {"GET", "/healthz/", 404}, {"POST", "/healthz", 405}, {"HEAD", "/healthz", 405}, {"PURGE", "/", 405}} {
		q, e := http.NewRequest(x.method, "http://"+addr+x.path, nil)
		mustOK(t, e)
		r, e := nodeClient.Do(q)
		mustOK(t, e)
		r.Body.Close()
		if r.StatusCode != x.code {
			t.Errorf("%s %s: %d", x.method, x.path, r.StatusCode)
		}
	}
}
