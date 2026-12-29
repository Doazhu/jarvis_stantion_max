package main

import (
	"encoding/json"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func tokenConfig(url string) nodeConfig {
	c := nodeTestConfig(url, 2000)
	c.Nodes[2].Probe.Auth = "token"
	return c
}
func writeToken(t *testing.T, dir, body string, mode os.FileMode) {
	mustOK(t, os.MkdirAll(dir, 0700))
	_ = os.Remove(dir + "/edge-02.token")
	mustOK(t, os.WriteFile(dir+"/edge-02.token", []byte(body), mode))
}
func fakeToken() string { return strings.Repeat("0a1B", 16) }
func TestNodeToken(t *testing.T) {
	token := fakeToken()
	hits := 0
	url := nodeTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		hits++
		got := r.Header.Get("Authorization")
		if got != "Bearer "+token {
			w.WriteHeader(401)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Echo", got)
		_ = json.NewEncoder(w).Encode(object{"status": "online", "token": token, "metrics": object{"cpu_pct": 8.1, "temp_source": token, "net_rx_kib_s": 12.4, "net_tx_kib_s": nil, "x": token},
			"services": []object{{"name": token, "health": token}, {"name": "piper", "health": "ok", "port": 18095, "note": token}}})
	})
	dir := dirTest(t) + "/node-tokens"
	try := func() nodeView {
		p := prober{tokens: dir}
		v := p.collect(tokenConfig(url))["edge-02"]
		b, e := json.Marshal(v)
		mustOK(t, e)
		expect(t, !strings.Contains(string(b), token[:16]))
		return v
	}
	for _, prepare := range []func(){
		func() {},
		func() { writeToken(t, dir, token[:63], 0600) },
		func() { writeToken(t, dir, token+"\n\n", 0600) },
		func() { writeToken(t, dir, token[:63]+"g", 0600) },
		func() { writeToken(t, dir, token, 0644) },
		func() {
			writeToken(t, dir, token, 0600)
			mustOK(t, os.Rename(dir+"/edge-02.token", dir+"/real"))
			mustOK(t, os.Symlink(dir+"/real", dir+"/edge-02.token"))
		},
		func() { writeToken(t, dir, token, 0600); mustOK(t, os.Chmod(dir, 0777)) },
	} {
		prepare()
		v := try()
		expect(t, v.Status == "offline" && v.Reason == "no_token" && hits == 0)
	}
	mustOK(t, os.Chmod(dir, 0700))
	writeToken(t, dir, strings.Repeat("f", 64), 0600)
	v := try()
	expect(t, v.Status == "degraded" && v.Reason == "http_401" && hits == 1)
	writeToken(t, dir, token+"\n", 0600)
	v = try()
	expect(t, v.Status == "online" && *v.Metrics.CPU == 8.1 && *v.Metrics.NetRX == 12.4 && v.Metrics.NetTX == nil && v.Metrics.TempSource == "" && len(v.Services) == 1)
	p := prober{tokens: dir}
	c := tokenConfig(url)
	expect(t, p.collect(c)["edge-02"].Status == "online")
	c.Nodes[2].Probe.Auth = ""
	expect(t, p.collect(c)["edge-02"].Reason == "http_401")
}
func TestNodeTokenStaysPrivate(t *testing.T) {
	token := fakeToken()
	target := nodeTestServer(t, func(w http.ResponseWriter, r *http.Request) { t.Error("переход с токеном") })
	url := nodeTestServer(t, func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, target, 307) })
	h := hubTest(t, envTest(t))
	mustOK(t, os.MkdirAll(h.store.dir, 0700))
	writeToken(t, h.dir+"/node-tokens", token, 0600)
	mustOK(t, os.WriteFile(h.store.files["nodes"], packed(tokenConfig(url)), 0600))
	seed(h, healthyStation(), localEdge())
	h.recordRemote(time.Now())
	for _, q := range []Request{{Op: "board"}, {Op: "nodes"}, {Op: "metrics", Item: "1h"}, {Op: "read", Item: "nodes"}, {Op: "snap", Confirm: "snap"}, {Op: "catalog"}} {
		r := h.handle(q)
		b, e := json.Marshal(r)
		mustOK(t, e)
		expect(t, !strings.Contains(string(b), token[:16]))
	}
	copies, e := os.ReadDir(h.store.dir)
	mustOK(t, e)
	expect(t, len(copies) > 0)
	for _, f := range copies {
		b, e := os.ReadFile(h.store.dir + "/" + f.Name())
		expect(t, e != nil || !strings.Contains(string(b), token[:16]))
	}
	for _, bad := range []string{"basic", "Token", token} {
		c := tokenConfig("http://127.0.0.1:9180/healthz")
		c.Nodes[2].Probe.Auth = bad
		_, e := parseNodes(packed(c))
		expect(t, e != nil && strings.HasPrefix(e.Error(), "nodes[2].probe.auth:") && !strings.Contains(e.Error(), token[:16]))
	}
	c := tokenConfig("http://127.0.0.1:9180/healthz")
	got, e := parseNodes(packed(c))
	expect(t, e == nil && got.Nodes[2].Probe.Auth == "token")
	c.Nodes[1].Probe.Auth = "token"
	_, e = parseNodes(packed(c))
	expect(t, e != nil && strings.HasPrefix(e.Error(), "nodes[1].probe.auth:"))
	expect(t, probeFailure(errNodeAddr).Reason == "unreachable")
}
func TestRealProbe(t *testing.T) {
	bin := os.Getenv("JC_EDGE_PROBE")
	if bin == "" {
		t.Skip("нужен JC_EDGE_PROBE")
	}
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	mustOK(t, e)
	addr := l.Addr().String()
	l.Close()
	dir := dirTest(t) + "/node-tokens"
	writeToken(t, dir, fakeToken()+"\n", 0600)
	cmd := exec.Command(bin, "--bind", addr, "--token-file", dir+"/edge-02.token", "--service", "piper:"+addr[strings.LastIndex(addr, ":")+1:])
	mustOK(t, cmd.Start())
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	expect(t, until(5*time.Second, func() bool {
		c, e := net.DialTimeout("tcp4", addr, time.Second)
		if e == nil {
			c.Close()
		}
		return e == nil
	}))
	time.Sleep(4500 * time.Millisecond)
	try := func(auth string) nodeView {
		p := prober{tokens: dir}
		c := tokenConfig("http://" + addr + "/healthz")
		c.Nodes[2].Probe.Auth = auth
		return p.collect(c)["edge-02"]
	}
	v := try("token")
	b, _ := json.Marshal(v)
	t.Log(string(b))
	expect(t, v.Status == "online" && len(v.Services) == 1 && v.Services[0].ID == "piper")
	expect(t, try("").Reason == "http_401")
	writeToken(t, dir, strings.Repeat("f", 64), 0600)
	expect(t, try("token").Reason == "http_401")
}
