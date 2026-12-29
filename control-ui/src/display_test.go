package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	options "jarviscontrol/opt"
	"jarviscontrol/panel"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"
)

var bannedRx = regexp.MustCompile(`(?i)redmi|телефон|смартфон|phone\b`)

func hubTest(t *testing.T, station *Node) *Node {
	h := newNode(dirTest(t), "hub")
	mustOK(t, os.MkdirAll(h.store.dir, 0700))
	h.remote = station.handle
	h.store.files["voice"] = station.store.files["voice"]
	station.store.files["display"] = station.store.files["options"]
	station.store.ready = func() error { return nil }
	return h
}
func seed(h *Node, station, local object) {
	r := outcome(errUnavailable)
	if station != nil {
		r = done(station)
	}
	v, state := compose(defaultNodes(), local, r, 12, nil)
	h.cache["board"] = cached{time.Now().Add(time.Minute), done(v)}
	h.seen = stationView{time.Now(), v["online"] == true, state}
}
func healthyStation() object {
	ok := object{"pid": 7, "ok": true, "http": 200, "ms": 3}
	return object{"mem": 900000, "total": 2097152, "uptime": 90, "mic": true, "bridge": object{"external_tts_enabled": true, "routing_rules": 12}, "meta": object{"ok": true, "mode": "normal"}, "audio": object{"state": 3, "mute": false},
		"services": object{"bridge": ok, "router": ok, "wake": ok, "agent": ok}, "model": "GigaChat-2-Pro", "hardware": hardware{"fb4", "fb5", true, panelSDK, true, false}}
}
func localEdge() object {
	return object{"mem": 1000000, "total": 4194304, "uptime": 90, "voice": "puriso", "rtf": 0.3, "vosk": 0, "services": object{"piper": object{"pid": 9, "ok": true, "http": 200, "ms": 4}}}
}

type displayReply struct {
	Rev        string       `json:"rev"`
	Configured bool         `json:"configured"`
	Source     string       `json:"source"`
	Config     panel.Config `json:"config"`
}

func readDisplay(t *testing.T, h *Node) displayReply {
	t.Helper()
	r := h.handle(Request{Op: "display"})
	expect(t, r.OK)
	var v displayReply
	mustOK(t, json.Unmarshal(r.Data, &v))
	return v
}
func editPanel(t *testing.T, c panel.Config, path string, x any) []byte {
	t.Helper()
	var m map[string]any
	mustOK(t, json.Unmarshal(packedCompact(c), &m))
	keys := strings.Split(path, ".")
	at := m
	for _, k := range keys[:len(keys)-1] {
		at = at[k].(map[string]any)
	}
	if _, ok := at[keys[len(keys)-1]]; !ok {
		t.Fatal("unknown field ", path)
	}
	at[keys[len(keys)-1]] = x
	return packedCompact(m)
}

type api struct {
	t      *testing.T
	w      *web
	cookie *http.Cookie
	csrf   string
}

func (a *api) do(method, path, origin string, body []byte) *httptest.ResponseRecorder {
	a.t.Helper()
	q := httptest.NewRequest(method, path, bytes.NewReader(body))
	q.Host = webAddr
	if origin != "" {
		q.Header.Set("Origin", origin)
	}
	q.Header.Set("Content-Type", "application/json")
	q.Header.Set("X-Jarvis-CSRF", a.csrf)
	if a.cookie != nil {
		q.AddCookie(a.cookie)
	}
	r := httptest.NewRecorder()
	a.w.ServeHTTP(r, q)
	if c := r.Result().Cookies(); len(c) > 0 {
		a.cookie = c[0]
	}
	var v struct{ CSRF string }
	if json.Unmarshal(r.Body.Bytes(), &v) == nil && v.CSRF != "" {
		a.csrf = v.CSRF
	}
	return r
}
func (a *api) want(code int, method, path string, body []byte) []byte {
	a.t.Helper()
	origin := ""
	if method != http.MethodGet {
		origin = "http://" + webAddr
	}
	r := a.do(method, path, origin, body)
	if r.Code != code {
		a.t.Fatalf("%s %s: %d, want %d: %.200s", method, path, r.Code, code, r.Body)
	}
	return r.Body.Bytes()
}
func signIn(t *testing.T, call Invoke) *api {
	d := dirTest(t)
	password := nonce()
	mustOK(t, writePassword(d, password))
	a := &api{t: t, w: newWeb(d, webAddr, call)}
	a.want(200, "GET", "/api/session", nil)
	a.want(200, "POST", "/api/login", packedCompact(object{"password": password}))
	return a
}

func TestDisplaySaveKeepsRest(t *testing.T) {
	n := envTest(t)
	h := hubTest(t, n)
	seed(h, healthyStation(), localEdge())
	rules, e := os.ReadFile(n.store.files["rules"])
	mustOK(t, e)
	before, e := options.Parse(fixture(t, "customizations"), options.All)
	mustOK(t, e)
	v := readDisplay(t, h)
	expect(t, !v.Configured && v.Source == "station" && v.Config.Validate() == nil)
	save := func(b []byte, rev string) Reply {
		q, e := saveRequest(packedCompact(object{"rev": rev, "config": json.RawMessage(b)}))
		mustOK(t, e)
		return h.handle(q)
	}
	next := editPanel(t, v.Config, "ring.brightness.night_max_pct", 7)
	expect(t, save(next, v.Rev).OK)
	expect(t, save(next, v.Rev).Error == errConflict.Error())
	saved := readDisplay(t, h)
	expect(t, saved.Configured && saved.Rev != v.Rev && saved.Config.Ring.Brightness.Night == 7)
	raw, e := os.ReadFile(n.store.files["options"])
	mustOK(t, e)
	after, e := options.Parse(raw, options.All)
	mustOK(t, e)
	expect(t, after.Display != nil && after.Ring != nil)
	after.Display, after.Ring = nil, nil
	expect(t, bytes.Equal(packed(before), packed(after)))
	info, e := os.Stat(n.store.files["options"])
	mustOK(t, e)
	expect(t, info.Mode().Perm() == 0600)
	now, e := os.ReadFile(n.store.files["rules"])
	mustOK(t, e)
	expect(t, bytes.Equal(rules, now))
	list, e := n.store.snapshots()
	mustOK(t, e)
	count := 0
	id := ""
	for _, x := range list {
		if x.Key == "display" {
			count++
			id = x.ID
		}
	}
	expect(t, count == 1)
	o := n.handle(Request{Op: "read", Item: "options"})
	expect(t, o.OK && !bytes.Contains(o.Data, []byte(`"display"`)) && !bytes.Contains(o.Data, []byte(`"ring"`)))
	var doc struct {
		Rev   string         `json:"rev"`
		Value options.Config `json:"value"`
	}
	mustOK(t, json.Unmarshal(o.Data, &doc))
	doc.Value.Guest.Enabled = true
	r := h.handle(Request{Op: "save", Item: "options", Rev: doc.Rev, Data: packedCompact(doc.Value), Confirm: "save"})
	expect(t, r.OK)
	kept := readDisplay(t, h)
	expect(t, kept.Configured && kept.Config.Ring.Brightness.Night == 7)
	r = h.handle(Request{Op: "restore", Item: "display", Rev: kept.Rev, Data: packedCompact(id), Confirm: "restore"})
	expect(t, r.OK)
	back := readDisplay(t, h)
	expect(t, !back.Configured)
	expect(t, back.Config.Ring.Brightness.Night == v.Config.Ring.Brightness.Night)
	raw, e = os.ReadFile(n.store.files["options"])
	mustOK(t, e)
	after, e = options.Parse(raw, options.All)
	mustOK(t, e)
	expect(t, after.Guest.Enabled && after.Display == nil && after.Ring == nil)
}
func TestDisplayFirstDefaultAndOldRouter(t *testing.T) {
	n := envTest(t)
	h := hubTest(t, n)
	seed(h, healthyStation(), localEdge())
	raw, e := os.ReadFile(n.store.files["options"])
	mustOK(t, e)
	v := readDisplay(t, h)
	q := Request{Op: "save", Item: "display", Rev: v.Rev, Data: packedCompact(v.Config), Confirm: "save"}
	n.store.ready = func() error { return userError("old") }
	r := h.handle(q)
	expect(t, !r.OK && r.Error == "old")
	now, e := os.ReadFile(n.store.files["options"])
	mustOK(t, e)
	expect(t, bytes.Equal(raw, now))
	list, e := n.store.snapshots()
	mustOK(t, e)
	expect(t, len(list) == 0)
	n.store.ready = func() error { return nil }
	expect(t, h.handle(q).OK)
	expect(t, readDisplay(t, h).Configured)
}
func TestDisplayRejects(t *testing.T) {
	m, e := displayDoc(fixture(t, "customizations"))
	mustOK(t, e)
	expect(t, !m.configured && m.notice == "")
	c := m.config
	grid := func(rows, width int, digit string) []string {
		out := make([]string, rows)
		for i := range out {
			out[i] = strings.Repeat(digit, width)
		}
		return out
	}
	five := [][]string{}
	for range 5 {
		five = append(five, grid(16, 25, "0"))
	}
	for path, list := range map[string][]any{
		"display.output_mode":              {"direct", "", "/dev/graphics/fb4"},
		"display.brightness.night_max_pct": {-1, 36, 100},
		"display.ticker.text":              {strings.Repeat("я", 200), "<script>", "a\nb", "/data/local/x"},
		"display.custom_bitmap.fps":        {0, 11, 1000},
		"display.custom_bitmap.palette":    {[]string{}, []string{"red"}, []string{"#12345"}},
		"display.custom_bitmap.frames":     {[][]string{grid(15, 25, "0")}, [][]string{grid(17, 25, "0")}, [][]string{grid(16, 24, "0")}, [][]string{grid(16, 26, "0")}, [][]string{grid(16, 25, "f")}, [][]string{grid(16, 25, "z")}, five},
		"ring.brightness.night_max_pct":    {36},
	} {
		for _, x := range list {
			b := editPanel(t, c, path, x)
			if _, e := patchDisplay(fixture(t, "customizations"), b); e == nil {
				t.Errorf("accepted %s=%v", path, x)
			}
		}
	}
	for _, s := range []string{`{}`, `null`, `[]`, `{"display":{},"ring":{}}`, strings.Replace(string(packedCompact(c)), `{"display":{`, `{"display":{"script":"x",`, 1), strings.Replace(string(packedCompact(c)), `{"display":{`, `{"display":{"output_mode":"preview",`, 1)} {
		if _, e := decodePanel([]byte(s)); e == nil {
			t.Error("accepted ", s[:min(60, len(s))])
		}
	}
}

type frameReply struct {
	State    string   `json:"state"`
	Origin   string   `json:"state_source"`
	Mode     string   `json:"output_mode"`
	Active   *bool    `json:"hardware_active"`
	Hardware hardware `json:"hardware"`
	oneFrame
	Frames []oneFrame `json:"frames"`
}
type oneFrame struct {
	Source string `json:"source"`
	Screen struct {
		Width, Height int
		Data          string
		Scene         string
		Pct           int `json:"brightness_pct"`
	} `json:"screen"`
	Ring struct {
		Segments int
		Data     string
		Pattern  string
		Pct      int `json:"brightness_pct"`
	} `json:"ring"`
}

func (f oneFrame) lit(t *testing.T) (int, int) {
	t.Helper()
	peak := func(s string, size int) int {
		b, e := base64.StdEncoding.DecodeString(s)
		mustOK(t, e)
		expect(t, len(b) == size)
		top := 0
		for _, x := range b {
			top = max(top, int(x))
		}
		return top
	}
	expect(t, f.Screen.Width == 25 && f.Screen.Height == 16 && f.Ring.Segments == 24)
	return peak(f.Screen.Data, 1200), peak(f.Ring.Data, 72)
}
func frameFrom(t *testing.T, r Reply) frameReply {
	t.Helper()
	expect(t, r.OK)
	var v frameReply
	mustOK(t, json.Unmarshal(r.Data, &v))
	expect(t, v.Active != nil && !*v.Active)
	return v
}
func TestDisplayFrames(t *testing.T) {
	n := envTest(t)
	h := hubTest(t, n)
	seed(h, healthyStation(), localEdge())
	base := readDisplay(t, h).Config
	f := frameFrom(t, h.handle(Request{Op: "frame"}))
	screen, _ := f.lit(t)
	expect(t, f.State == "idle" && f.Origin == "live" && f.Mode == panel.Preview && screen > 0 && f.Hardware.Exclusive && f.Hardware.Owner == panelSDK && !f.Hardware.Writer)
	ask := func(x object) frameReply {
		t.Helper()
		return frameFrom(t, h.handle(Request{Op: "preview-state", Data: packedCompact(x)}))
	}
	for _, s := range panel.Names {
		v := ask(object{"state": s, "frames": 3, "fps": 5})
		expect(t, v.State == s && v.Origin == "preview" && len(v.Frames) == 3)
		for _, x := range v.Frames {
			x.lit(t)
			if s == "night" {
				expect(t, x.Screen.Pct <= panel.NightCeiling && x.Ring.Pct <= panel.NightCeiling)
			}
		}
	}
	draft := func(mode string) json.RawMessage { return editPanel(t, base, "display.output_mode", mode) }
	v := ask(object{"state": "speaking", "draft": draft(panel.Preview)})
	screen, ring := v.Frames[0].lit(t)
	expect(t, screen > 0 && ring > 0 && v.Mode == "preview")
	v = ask(object{"state": "speaking", "draft": draft("hardware_disabled")})
	screen, ring = v.Frames[0].lit(t)
	expect(t, screen == 0 && ring == 0 && v.Mode == "hardware_disabled")
	v = ask(object{"state": "speaking", "draft": draft("sdk_native")})
	screen, _ = v.Frames[0].lit(t)
	expect(t, screen > 0 && v.Mode == "sdk_native")
	expect(t, !readDisplay(t, h).Configured)
	for _, x := range []object{{}, {"state": "party"}, {"state": "idle", "frames": 0}, {"state": "idle", "frames": 25}, {"state": "idle", "fps": 11}, {"state": "idle", "path": "/dev/fb4"}, {"state": "idle", "draft": object{}}} {
		expect(t, !h.handle(Request{Op: "preview-state", Data: packedCompact(x)}).OK)
	}
	seed(h, nil, localEdge())
	h.remote = nil
	f = frameFrom(t, h.handle(Request{Op: "frame"}))
	expect(t, f.State == "error" && f.Origin == "offline" && !f.Hardware.Exclusive)
}
func TestLiveState(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	for want, edit := range map[string]func(object){
		"idle":     func(object) {},
		"night":    func(x object) { x["meta"] = object{"ok": true, "mode": "night"} },
		"guest":    func(x object) { x["meta"] = object{"ok": true, "mode": "guest", "night": true} },
		"mute":     func(x object) { x["audio"] = object{"state": 0, "mute": true} },
		"error":    func(x object) { x["mic"] = false },
		"fallback": func(x object) { x["last_voice"] = voiceMark{now.Unix() - 5, "yandex_fallback"} },
	} {
		x := healthyStation()
		edit(x)
		var s stationState
		mustOK(t, json.Unmarshal(packedCompact(x), &s))
		got, origin := stationView{now, true, s}.current(now)
		if got != want || origin != "live" {
			t.Errorf("%s: %s %s", want, got, origin)
		}
		expect(t, strings.Contains(strings.Join(liveStates, " "), want))
		in := stationView{now, true, s}.input(got, now)
		expect(t, in.Night == (want == "night" || want == "guest"))
		c := panel.Default("#FFFFFF", "#FFFFFF", 100, 35, "23:00", "07:00")
		c.Display.Schedule.Enabled = false
		if f := panel.Render(c, in); in.Night {
			expect(t, f.ScreenPct <= panel.NightCeiling && f.RingPct <= panel.NightCeiling)
		}
	}
}
func TestWeatherFile(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	p := dirTest(t) + weatherName
	for _, x := range []struct {
		body string
		mode os.FileMode
		ok   bool
	}{
		{`{"temp_c":-4.5,"condition":"snowy","at":%d}`, 0600, true},
		{`{"temp_c":-4.5,"condition":"snowy","at":%d}`, 0644, false},
		{`{"temp_c":400,"condition":"snowy","at":%d}`, 0600, false},
		{`{"temp_c":4,"condition":"lava","at":%d}`, 0600, false},
		{`{"temp_c":4,"condition":"snowy","at":%d,"cmd":"x"}`, 0600, false},
	} {
		_ = os.Remove(p)
		mustOK(t, os.WriteFile(p, []byte(fmt.Sprintf(x.body, now.Unix()-60)), x.mode))
		mustOK(t, os.Chmod(p, x.mode))
		expect(t, (readWeather(p, now) != nil) == x.ok)
		expect(t, readWeather(p, now.Add(4*time.Hour)) == nil)
	}
}
func TestDisplayAPI(t *testing.T) {
	n := envTest(t)
	h := hubTest(t, n)
	call := func(q Request) Reply { seed(h, healthyStation(), localEdge()); return h.handle(q) }
	a := signIn(t, call)
	gets := []string{"/api/nodes", "/api/display/config", "/api/display/frame"}
	posts := []string{"/api/display/config", "/api/display/preview-state"}
	guest := &api{t: t, w: a.w}
	guest.want(200, "GET", "/api/session", nil)
	for _, p := range gets {
		guest.want(401, "GET", p, nil)
		b := a.want(200, "GET", p, nil)
		if m := bannedRx.Find(b); m != nil {
			t.Fatalf("%s leaks %s", p, m)
		}
	}
	for _, p := range posts {
		guest.want(401, "POST", p, []byte(`{}`))
		for _, origin := range []string{"", "https://other.invalid"} {
			expect(t, a.do("POST", p, origin, []byte(`{}`)).Code == 403)
		}
		good := a.csrf
		a.csrf = "bad"
		a.want(403, "POST", p, []byte(`{}`))
		a.csrf = good
		a.want(400, "POST", p, []byte(`{}`))
		a.want(413, "POST", p, bytes.Repeat([]byte(" "), panelInput+1))
	}
	var v struct{ Data displayReply }
	mustOK(t, json.Unmarshal(a.want(200, "GET", "/api/display/config", nil), &v))
	body := packedCompact(object{"rev": v.Data.Rev, "config": json.RawMessage(editPanel(t, v.Data.Config, "display.brightness.night_max_pct", 9))})
	b := a.want(200, "POST", "/api/display/config", body)
	mustOK(t, json.Unmarshal(b, &v))
	expect(t, v.Data.Configured && v.Data.Config.Display.Brightness.Night == 9)
	a.want(409, "POST", "/api/display/config", body)
	n.store.ready = func() error { return userError("old") }
	next := packedCompact(object{"rev": v.Data.Rev, "config": json.RawMessage(editPanel(t, v.Data.Config, "display.brightness.night_max_pct", 8))})
	a.want(503, "POST", "/api/display/config", next)
	a.want(400, "POST", "/api/display/config", bytes.Replace(next, []byte(`"config":`), []byte(`"path":"/etc","config":`), 1))
	a.want(400, "POST", "/api/display/config", packedCompact(object{"rev": v.Data.Rev, "reset": true, "config": v.Data.Config}))
	a.want(409, "POST", "/api/display/config", packedCompact(object{"rev": strings.Repeat("0", 64), "reset": true}))
	b = a.want(200, "POST", "/api/display/config", packedCompact(object{"rev": v.Data.Rev, "reset": true}))
	mustOK(t, json.Unmarshal(b, &v))
	expect(t, !v.Data.Configured)
	raw, e := os.ReadFile(n.store.files["options"])
	mustOK(t, e)
	expect(t, !hasPanel(raw))
	b = a.want(200, "POST", "/api/display/preview-state", []byte(`{"state":"guest","frames":24,"fps":10}`))
	expect(t, !bannedRx.Match(b) && len(b) < 64<<10)
	b = a.want(200, "POST", "/api/run", []byte(`{"op":"board"}`))
	expect(t, !bannedRx.Match(b) && bytes.Contains(b, []byte(`"edge-01"`)) && bytes.Contains(b, []byte(`"Доп. сервер 01"`)))
	for _, p := range []string{"/", "/app.js", "/app.css", "/server.svg"} {
		if m := bannedRx.Find(a.want(200, "GET", p, nil)); m != nil {
			t.Fatalf("%s leaks %s", p, m)
		}
	}
	a.want(404, "GET", "/phone.svg", nil)
}
func TestNodesDocument(t *testing.T) {
	h := hubTest(t, envTest(t))
	r := h.handle(Request{Op: "read", Item: "nodes"})
	expect(t, r.OK)
	var v struct {
		Rev   string     `json:"rev"`
		Value nodeConfig `json:"value"`
	}
	mustOK(t, json.Unmarshal(r.Data, &v))
	expect(t, len(v.Value.Nodes) == 2 && v.Value.Nodes[1].ID == "edge-01")
	v.Value.Nodes = append(v.Value.Nodes, nodeSpec{"edge-02", "edge-02", "Доп. сервер 02", nodeAux, []string{"tts"}, "edge-02.local", nodeProbe{Type: "http", URL: "http://127.0.0.1:1/healthz", TimeoutMS: 300}})
	r = h.handle(Request{Op: "save", Item: "nodes", Rev: v.Rev, Data: packedCompact(v.Value), Confirm: "save"})
	expect(t, r.OK)
	cfg, e := h.store.read("nodes")
	mustOK(t, e)
	c, e := parseNodes(cfg.Full)
	mustOK(t, e)
	expect(t, len(c.Nodes) == 3)
	views := boardNodes(c, nil, false, 0, localEdge(), h.probes.collect(c))
	expect(t, views[0].Status == "offline" && views[1].Status == "online" && views[2].Status == "offline")
	v.Value.Nodes[2].Probe.URL = "http://203.0.113.5:80/"
	r = h.handle(Request{Op: "save", Item: "nodes", Rev: sum(cfg.Full), Data: packedCompact(v.Value), Confirm: "save"})
	expect(t, !r.OK && strings.Contains(r.Error, "nodes[2].probe.url"))
}
func TestDisplayPartialFile(t *testing.T) {
	m, e := displayDoc(fixture(t, "customizations"))
	mustOK(t, e)
	o, e := options.Parse(fixture(t, "customizations"), options.All)
	mustOK(t, e)
	m.config.Ring.Brightness.Night = 7
	o.Ring = packedCompact(m.config.Ring)
	v, e := displayDoc(packed(o))
	mustOK(t, e)
	expect(t, v.configured && v.notice == "" && v.config.Ring.Brightness.Night == 7)
	o.Display = json.RawMessage(`{"output_mode":"x"}`)
	v, e = displayDoc(packed(o))
	mustOK(t, e)
	expect(t, v.configured && strings.Contains(v.notice, "display") && v.config.Ring.Brightness.Night == 7 && v.config.Validate() == nil)
	_, e = movePanel(fixture(t, "customizations"), packed(o))
	expect(t, e != nil)
}
func TestDisplaySaveAnswersFromResult(t *testing.T) {
	n := envTest(t)
	h := hubTest(t, n)
	seed(h, healthyStation(), localEdge())
	v := readDisplay(t, h)
	reads := 0
	h.remote = func(q Request) Reply {
		if q.Op != "save" {
			reads++
			return outcome(errUnavailable)
		}
		return n.handle(q)
	}
	a := signIn(t, h.handle)
	next := editPanel(t, v.Config, "ring.brightness.night_max_pct", 6)
	var x struct{ Data displayReply }
	mustOK(t, json.Unmarshal(a.want(200, "POST", "/api/display/config", packedCompact(object{"rev": v.Rev, "config": json.RawMessage(next)})), &x))
	expect(t, x.Data.Source == "station" && len(x.Data.Rev) == 64 && x.Data.Rev != v.Rev && x.Data.Config.Ring.Brightness.Night == 6)
	clear(h.cache)
	reads = 0
	for range 5 {
		seed(h, nil, localEdge())
		expect(t, frameFrom(t, h.handle(Request{Op: "frame"})).State == "error")
	}
	expect(t, reads == 1)
}
func TestNodesRepair(t *testing.T) {
	h := hubTest(t, envTest(t))
	mustOK(t, atomicFile(h.store.files["nodes"], []byte(`{"version":1,}`)))
	r := h.handle(Request{Op: "read", Item: "nodes"})
	expect(t, r.OK)
	var v struct {
		Rev, Notice string
		Value       json.RawMessage
	}
	mustOK(t, json.Unmarshal(r.Data, &v))
	expect(t, v.Notice != "" && v.Rev == sum([]byte(`{"version":1,}`)))
	b := h.handle(Request{Op: "nodes"})
	expect(t, b.OK && bytes.Contains(b.Data, []byte("nodes_error")))
	if r = h.handle(Request{Op: "save", Item: "nodes", Rev: v.Rev, Data: v.Value, Confirm: "save"}); !r.OK {
		t.Fatal(r.Error)
	}
	d, e := h.store.read("nodes")
	mustOK(t, e)
	expect(t, d.Notice == "")
	list, e := h.store.snapshots()
	mustOK(t, e)
	expect(t, len(list) == 1 && list[0].Digest == v.Rev)
}
func TestSlowNodeDoesNotBlock(t *testing.T) {
	free := make(chan struct{})
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-free
		fmt.Fprint(w, `{"status":"online"}`)
	}))
	defer s.Close()
	c := defaultNodes()
	c.Nodes = append(c.Nodes, nodeSpec{"edge-02", "edge-02", "Доп. сервер 02", nodeAux, []string{}, "edge-02.local", nodeProbe{Type: "http", URL: s.URL + "/healthz", TimeoutMS: 3000}})
	var p prober
	at := time.Now()
	v := p.latest(c, 50*time.Millisecond)
	expect(t, time.Since(at) < time.Second && v["edge-02"].Reason == "pending")
	close(free)
	for range 100 {
		if v = p.latest(c, 50*time.Millisecond); v["edge-02"].Status == "online" {
			break
		}
	}
	expect(t, v["edge-02"].Status == "online")
}
