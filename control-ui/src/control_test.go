package main

import (
	"bytes"
	"crypto/tls"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"jarviscontrol/rule"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func mustOK(t *testing.T, e error) {
	t.Helper()
	if e != nil {
		t.Fatal(e)
	}
}
func expect(t *testing.T, b bool) {
	t.Helper()
	if !b {
		t.Fatal("invariant failed")
	}
}
func dirTest(t *testing.T) string { d := t.TempDir(); mustOK(t, os.Chmod(d, 0700)); return d }
func fixture(t *testing.T, name string) []byte {
	v, e := os.ReadFile("testdata/" + name + ".json")
	mustOK(t, e)
	return v
}
func sample(t *testing.T) []byte {
	return packed(object{"routing": json.RawMessage(fixture(t, "routing")), "external_tts": Ext{true, true, 5200, 480, 14000}, "conversation_log": object{"enabled": false}})
}
func envTest(t *testing.T) *Node {
	d := dirTest(t)
	n := newNode(d, "station")
	s := n.store
	mustOK(t, os.Mkdir(s.dir, 0700))
	s.files = map[string]string{}
	s.validator = func(b []byte) error { _, e := bridgeDoc(b); return e }
	s.apply = func(string, []byte, []byte) error { return nil }
	s.state = func(op, rev string, data []byte) error { return atomicFile(s.files["language"], data) }
	for k, b := range map[string][]byte{"options": fixture(t, "customizations"), "rules": sample(t), "voice": fixture(t, "voice"), "language": packed(object{"profanity": "mirror", "recent_jokes": []string{"invisible-test"}, "recent_openings": []string{"private-test"}, "last_addressing": "сэр"}), "policy": packed(object{"primary_model": "GigaChat-2-Pro", "think_model": "deepseek/deepseek-v4.1-flash-1214", "primary_timeout_s": 10, "voice_budget_ms": 44000, "profanity_fallback_to_think": true, "unlisted": "internal-test"}), "persona-core": []byte("Кратко."), "persona-primary": []byte("Обычный."), "persona-advanced": []byte("Подробно.")} {
		p := filepath.Join(d, k)
		s.files[k] = p
		mustOK(t, atomicFile(p, b))
	}
	s.files["external"] = s.files["rules"]
	return n
}
func TestRouting(t *testing.T) {
	node := envTest(t)
	for k := range node.store.files {
		d, e := node.store.read(k)
		mustOK(t, e)
		expect(t, len(d.Public) > 0)
	}
	cfg, e := bridgeDoc(sample(t))
	mustOK(t, e)
	p, e := rule.CompileRouting(cfg.Routing)
	mustOK(t, e)
	count, n, e := cases(cfg.Routing)
	mustOK(t, e)
	t.Logf("dry_run=%d/822 rules=%d revision=%s api=0", count, n, p.Revision())
	expect(t, count == 822 && n == 12 && p.Revision() == "387c357c12e99ddc")
	for _, row := range [][3]string{{"какая температура на улице", "yandex_services", "Яндекс"}, {"какая температура в спальне", "yandex_smart_home", "Яндекс"}, {"ДАЛЬШЕ", "jarvis_spotify_tv_aliases", "JARVIS_LOCAL_EXEC"}, {"подумай, почему", "jarvis_think", "DeepSeek V4.1 Flash"}, {"сколько времени", "yandex_services", "Яндекс"}, {"кто говорит громче", "jarvis_default", "GigaChat-2-Pro"}} {
		r := node.handle(Request{Op: "dry", Data: packed(object{"text": row[0]})})
		if !r.OK || !bytes.Contains(r.Data, []byte(row[1])) || !bytes.Contains(r.Data, []byte(row[2])) || !bytes.Contains(r.Data, []byte(`"api_calls":0`)) {
			t.Fatalf("dry mismatch %s: %s %s", row[1], r.Data, r.Error)
		}
	}
}
func TestSpotifyBlendTransport(t *testing.T) {
	q := Request{Op: "transport", Item: "blend", Confirm: "transport"}
	if !allowed(q) || spotifyAction(commands[q.Item]) != blend {
		t.Fatal("Blend must use the voice command accepted by the router")
	}
	q.Confirm = ""
	if allowed(q) {
		t.Fatal("request without confirmation")
	}
	q.Confirm = "transport"
	q.Data = packed(object{"uri": "arbitrary"})
	if allowed(q) {
		t.Fatal("playlist URI supplied by client")
	}
}

func TestGuard(t *testing.T) {
	for _, q := range []Request{{Op: "reload"}, {Op: "read", Item: "../../keys"}, {Op: "read", Item: "config"}, {Op: "board;exit"}, {Op: "save", Item: "options"}, {Op: "transport", Item: "next; id", Confirm: "transport"}, {Op: "speaker", Item: "s", Confirm: "speaker"}, {Op: "mode", Item: "rm", Confirm: "mode"}, {Op: "transport", Item: "day", Confirm: "transport", Data: packed("$(id)")}} {
		expect(t, !allowed(q))
	}
	s := envTest(t).store
	for _, name := range []string{"a/b", "../policy", "a;echo", "", string([]byte{0})} {
		_, e := s.past("rules", name)
		expect(t, e != nil)
	}
	expect(t, !strict([]byte(`{"op":"read","op":"save"}`), &Request{}))
	dir := dirTest(t)
	target := filepath.Join(dir, "canary")
	mustOK(t, atomicFile(target, []byte("clean")))
	mustOK(t, os.Symlink(target, dir+"/link"))
	expect(t, atomicFile(dir+"/link", []byte("changed")) != nil)
	_, e := safeRead(dir+"/link", 512, 0600)
	expect(t, e != nil)
	mustOK(t, os.Link(target, dir+"/hard"))
	_, e = safeRead(dir+"/hard", 512, 0600)
	expect(t, e != nil)
	mustOK(t, os.Chmod(dir, 0777))
	expect(t, !goodDir(dir))
}
func TestConfig(t *testing.T) {
	s := envTest(t).store
	d, e := s.read("rules")
	mustOK(t, e)
	var v Rules
	mustOK(t, json.Unmarshal(d.Public, &v))
	v.Items[2].Regex = "(" + v.Items[2].Regex
	for _, b := range [][]byte{packed(v), []byte("{"), []byte("null"), []byte("{}")} {
		_, e = s.commit("rules", sum(d.Full), b, "edit")
		expect(t, e != nil)
	}
	mustOK(t, json.Unmarshal(d.Public, &v))
	v.Items[0].Regex = ".*"
	_, e = s.commit("rules", sum(d.Full), packed(v), "edit")
	expect(t, e != nil)
	live, e := s.read("rules")
	mustOK(t, e)
	expect(t, bytes.Equal(live.Full, d.Full))
	mustOK(t, json.Unmarshal(d.Public, &v))
	v.Items[2].Regex = "(?:" + v.Items[2].Regex + ")"
	checked := false
	s.validator = func([]byte) error { checked = true; return errInvalid }
	_, e = s.commit("rules", sum(d.Full), packed(v), "edit")
	expect(t, checked && e != nil)
	list, e := s.snapshots()
	mustOK(t, e)
	expect(t, len(list) == 0)
	live, e = s.read("rules")
	mustOK(t, e)
	expect(t, bytes.Equal(live.Full, d.Full))
	a, e := s.read("voice")
	mustOK(t, e)
	var z Voice
	mustOK(t, json.Unmarshal(a.Public, &z))
	z.Length = 1.12
	_, e = s.commit("voice", sum(a.Full), packed(z), "edit")
	mustOK(t, e)
	z.Voice = "../shell"
	expect(t, !validVoice(z))
	x, e := s.read("external")
	mustOK(t, e)
	var v2 Ext
	mustOK(t, json.Unmarshal(x.Public, &v2))
	v2.Max = 481
	expect(t, !validExternal(v2))
	for _, b := range []string{`"password=never"`, `"  "`, `"DEEPSEEK_API_KEY=this"`, `"access_token: never"`, `"recent_jokes: private"`} {
		_, e = patch("persona-core", nil, []byte(b))
		expect(t, e != nil)
	}
}
func TestAtomic(t *testing.T) {
	s := envTest(t).store
	d, e := s.read("persona-core")
	mustOK(t, e)
	stale := sum(d.Full)
	r, e := s.commit("persona-core", stale, packed("Раз."), "edit")
	mustOK(t, e)
	_, e = s.commit("persona-core", stale, packed("Два."), "edit")
	expect(t, e == errConflict)
	x, e := s.snapshots()
	mustOK(t, e)
	expect(t, len(x) == 1 && x[0].Digest == stale && privateDir(s.dir+"/"+x[0].ID))
	rev := sum(r.Full)
	r, e = s.commit("persona-core", rev, packed(x[0].ID), "restore")
	mustOK(t, e)
	expect(t, bytes.Equal(r.Full, d.Full))
	s.apply = func(k string, b, a []byte) error {
		if bytes.Equal(a, d.Full) {
			return nil
		}
		return errors.New("unconfirmed")
	}
	_, e = s.commit("persona-core", sum(r.Full), packed("Failed"), "edit")
	expect(t, e != nil)
	live, e := s.read("persona-core")
	mustOK(t, e)
	expect(t, bytes.Equal(live.Full, d.Full))
	s.apply = func(string, []byte, []byte) error { return nil }
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 100; i++ {
			b, e := s.read("persona-core")
			if e != nil || len(b.Full) < 1 {
				t.Error("torn read")
				return
			}
		}
	}()
	for i := 0; i < 10; i++ {
		r, e = s.commit("persona-core", sum(r.Full), packed(strings.Repeat("д", i+1)), "edit")
		mustOK(t, e)
	}
	wg.Wait()
	x, e = s.snapshots()
	mustOK(t, e)
	expect(t, len(x) == 7)
	mustOK(t, atomicFile(s.dir+"/"+x[0].ID+"/data", []byte("broken")))
	_, e = s.past("persona-core", x[0].ID)
	expect(t, e == errPerm)
}
func TestRedactionModes(t *testing.T) {
	n := envTest(t)
	for _, k := range []string{"language", "policy", "options"} {
		d, e := n.store.read(k)
		mustOK(t, e)
		expect(t, !bytes.Contains(d.Public, []byte("-test")))
	}
	for _, k := range []string{"guest", "night", "normal", "eco", "eco"} {
		key := "options"
		if k == "eco" {
			key = "rules"
		}
		d, e := n.store.read(key)
		mustOK(t, e)
		var v Rules
		if k == "eco" {
			mustOK(t, json.Unmarshal(d.Public, &v))
		}
		r := n.handle(Request{Op: "mode", Confirm: "mode", Item: k, Rev: sum(d.Full), Data: packed(!v.Eco)})
		if !r.OK {
			t.Fatalf("mode=%s %s", k, r.Error)
		}
	}
	d, e := n.store.read("language")
	mustOK(t, e)
	r := n.handle(Request{Op: "forget", Rev: sum(d.Full), Confirm: "forget"})
	expect(t, r.OK && !bytes.Contains(r.Data, []byte("-test")))
	l, e := n.store.snapshots()
	mustOK(t, e)
	for _, s := range l {
		r := n.handle(Request{Op: "diff", Item: s.Key, Data: packed(s.ID)})
		expect(t, r.OK && !bytes.Contains(r.Data, []byte("-test")))
	}
	m, ok := routerLine([]byte("2026/01/02 00:00:00 route=think provider=polza prompt_tokens=8 http_status=200 answer_chars=12 text=invisible-test api_calls=1"))
	expect(t, ok && m.Prefill == 8 && m.Calls == 1 && !bytes.Contains(packed(m), []byte("invisible")))
	m, ok = voiceLine(packedCompact(object{"msg": "external_tts", "time": time.Now(), "route": "llm", "rule": "unsafe-test", "tts": "piper", "reason": "private-test", "text": "hidden-test"}))
	expect(t, ok && !bytes.Contains(packed(m), []byte("-test")))
}
func packedCompact(x any) []byte { b, _ := json.Marshal(x); return b }

func TestWeb(t *testing.T) {
	d := dirTest(t)
	tok := nonce()
	count := 0
	w := newWeb(d, webAddr, func(q Request) Reply { count++; return done(true) })
	var sidCookie *http.Cookie
	csrf := ""
	query := func(method, path, origin string, p any, code int) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, bytes.NewReader(packed(p)))
		r.Host = webAddr
		r.Header.Set("Origin", origin)
		r.Header.Set("X-Jarvis-CSRF", csrf)
		r.Header.Set("Content-Type", "application/json")
		if sidCookie != nil {
			r.AddCookie(sidCookie)
		}
		rw := httptest.NewRecorder()
		w.ServeHTTP(rw, r)
		if rw.Code != code {
			t.Fatalf("%s %s got %d expected %d", method, path, rw.Code, code)
		}
		if bytes.Contains(rw.Body.Bytes(), []byte(tok)) {
			t.Fatal("reflected credential")
		}
		cookies := rw.Result().Cookies()
		if len(cookies) > 0 {
			sidCookie = cookies[0]
			expect(t, sidCookie.HttpOnly && sidCookie.SameSite == http.SameSiteStrictMode)
		}
		var v struct{ CSRF string }
		if json.Unmarshal(rw.Body.Bytes(), &v) == nil && v.CSRF != "" {
			csrf = v.CSRF
		}
		return rw
	}
	origin := "http://" + webAddr
	req := object{"op": "board"}
	query("POST", "/api/run", origin, req, 401)
	query("GET", "/api/session", "", nil, 200)
	query("POST", "/api/login", origin, object{"password": tok}, 401)
	mustOK(t, writePassword(d, tok))
	query("POST", "/api/login", origin, object{"password": "bad"}, 401)
	query("POST", "/api/login", "https://other.invalid", object{"password": tok}, 403)
	old := sidCookie.Value
	query("POST", "/api/login", origin, object{"password": tok}, 200)
	expect(t, sidCookie.Value != old)
	cur := csrf
	csrf = "bad"
	query("POST", "/api/run", origin, req, 403)
	csrf = cur
	for _, method := range []string{"POST", "DELETE", "PUT", "PATCH"} {
		query(method, "/api/run", "", req, 403)
		query(method, "/api/run", "https://other.invalid", req, 403)
	}
	query("POST", "/api/run", origin, object{"op": "transport", "item": "next && exit", "confirm": "transport"}, 400)
	query("POST", "/api/run", origin, object{"op": "read", "item": "../credential"}, 400)
	query("GET", "/../credential", "", nil, 404)
	query("GET", "/api/session?token=x", "", nil, 403)
	expect(t, count == 0)
	query("POST", "/api/run", origin, req, 200)
	expect(t, count == 1)
	for _, file := range []string{"/", "/app.css", "/app.js"} {
		r := query("GET", file, "", nil, 200)
		expect(t, r.Header().Get("Content-Security-Policy") != "" && strings.Contains(r.Header().Get("Cache-Control"), "no-store"))
	}
	query("POST", "/api/logout", origin, object{}, 200)
	query("GET", "/api/session", "", nil, 200)
	query("POST", "/api/run", origin, req, 401)
	query("POST", "/api/login", origin, object{"password": tok}, 200)
	mustOK(t, writePassword(d, nonce()))
	query("POST", "/api/run", origin, req, 401)
	expect(t, !passwordGood("1234567"))
	mustOK(t, os.Chmod(d+"/credential", 0644))
	v, _ := w.credential()
	expect(t, v == nil)
}
func TestWire(t *testing.T) {
	hub := dirTest(t)
	station := dirTest(t)
	wrong := dirTest(t)
	for d, v := range map[string]string{hub: "hub", station: "station", wrong: "station"} {
		mustOK(t, identity(d, v))
	}
	copyPublic := func(from, to string) {
		b, e := safeRead(from+"/public.pem", 3072, 0600)
		mustOK(t, e)
		mustOK(t, atomicFile(to+"/peer.pem", b))
	}
	copyPublic(station, hub)
	copyPublic(hub, station)
	copyPublic(hub, wrong)
	a, e := transportTLS(hub, "hub")
	mustOK(t, e)
	for _, who := range []string{station, wrong} {
		b, e := transportTLS(who, "station")
		mustOK(t, e)
		s, c := net.Pipe()
		defer s.Close()
		defer c.Close()
		s.SetDeadline(time.Now().Add(3 * time.Second))
		c.SetDeadline(time.Now().Add(3 * time.Second))
		x, y := tls.Server(s, a), tls.Client(c, b)
		ch := make(chan error, 1)
		go func() { e := x.Handshake(); ch <- e }()
		e = y.Handshake()
		if e == nil && who == wrong {
			_, _ = io.CopyN(io.Discard, y, 1)
		}
		z := <-ch
		if who == station {
			mustOK(t, e)
			mustOK(t, z)
		} else {
			expect(t, z != nil)
		}
	}
	var h [4]byte
	binary.BigEndian.PutUint32(h[:], maxInput+1)
	s, c := net.Pipe()
	defer s.Close()
	defer c.Close()
	go func() { s.Write(h[:]); s.Close() }()
	expect(t, receive(c, &Request{}, maxInput) != nil)
}

func TestScopedRestore(t *testing.T) {
	n := envTest(t)
	s := n.store
	d, e := s.read("rules")
	mustOK(t, e)
	v, e := s.backup("rules", "manual", d.Full)
	mustOK(t, e)
	x := n.handle(Request{Op: "mode", Item: "eco", Data: packed(true), Confirm: "mode", Rev: sum(d.Full)})
	expect(t, x.OK)
	after, e := s.read("external")
	mustOK(t, e)
	var a Ext
	mustOK(t, json.Unmarshal(after.Public, &a))
	a.Timeout = 4500
	_, e = s.commit("external", sum(after.Full), packed(a), "edit")
	mustOK(t, e)
	now, e := s.read("rules")
	mustOK(t, e)
	old, e := s.commit("rules", sum(now.Full), packed(v.ID), "restore")
	mustOK(t, e)
	cfg, e := bridgeDoc(old.Full)
	mustOK(t, e)
	pol, e := rule.CompileRouting(cfg.Routing)
	mustOK(t, e)
	expect(t, pol.Revision() == "387c357c12e99ddc" && cfg.External.Timeout == 4500)
}
func TestResponseIsPrivate(t *testing.T) {
	n := envTest(t)
	for _, k := range []string{"language", "options", "policy", "external", "rules", "voice", "persona-core"} {
		b := n.handle(Request{Op: "read", Item: k})
		expect(t, b.OK)
		for _, term := range []string{"prompt\":", "secret" + "s.env", "authorization", "access_token", "recent_openings", "recent_jokes", "private-test", "invisible-test", "internal-test", "token_file"} {
			if bytes.Contains(bytes.ToLower(b.Data), []byte(term)) {
				t.Fatal(k, term)
			}
		}
	}
	for _, s := range []string{"../router.json", "id;whoami", "exec", "command", "redirect", "source"} {
		expect(t, !resourceName(s))
	}
}
