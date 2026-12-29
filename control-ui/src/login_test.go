package main

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
)

type slowBody struct {
	started, release chan struct{}
	once             sync.Once
	r                io.Reader
}

func (b *slowBody) Read(p []byte) (int, error) {
	b.once.Do(func() { close(b.started); <-b.release })
	return b.r.Read(p)
}
func TestLoginCooldownSlowBody(t *testing.T) {
	d := dirTest(t)
	password := nonce()
	mustOK(t, writePassword(d, password))
	a := &api{t: t, w: newWeb(d, webAddr, func(Request) Reply { return done(true) })}
	a.want(200, "GET", "/api/session", nil)
	wrong := packedCompact(object{"password": "wrong-" + nonce()[:16]})
	const n = 9
	bodies := make([]*slowBody, n)
	results := make([]chan int, n)
	for i := range n {
		text := wrong
		if i == n-1 {
			text = packedCompact(object{"password": password})
		}
		bodies[i] = &slowBody{started: make(chan struct{}), release: make(chan struct{}), r: bytes.NewReader(text)}
		results[i] = make(chan int, 1)
		q := httptest.NewRequest(http.MethodPost, "/api/login", bodies[i])
		q.Host = webAddr
		q.Header.Set("Origin", "http://"+webAddr)
		q.Header.Set("Content-Type", "application/json")
		q.Header.Set("X-Jarvis-CSRF", a.csrf)
		q.AddCookie(a.cookie)
		go func() {
			r := httptest.NewRecorder()
			a.w.ServeHTTP(r, q)
			results[i] <- r.Code
		}()
		<-bodies[i].started
	}
	codes := make([]int, n)
	for i := range n {
		close(bodies[i].release)
		codes[i] = <-results[i]
	}
	if want := []int{401, 401, 401, 401, 401, 429, 429, 429, 429}; !slices.Equal(codes, want) {
		t.Fatal(codes)
	}
}
func TestBadDataCodes(t *testing.T) {
	n := envTest(t)
	a := signIn(t, n.handle)
	run := func(code int, text string, q Request) {
		t.Helper()
		b := a.want(code, "POST", "/api/run", packedCompact(q))
		if !bytes.Contains(b, []byte(text)) {
			t.Fatalf("%s %s: %s", q.Op, q.Item, b)
		}
	}
	const bad, lost = "Неверный формат данных", "Снимок не найден"
	for item, list := range map[string][]string{
		"options":      {`5`, `"x"`, `[]`, `true`},
		"rules":        {`5`, `[]`, `{"eco":"да","rules":[]}`, `{}`},
		"external":     {`"x"`, `{"enabled":1}`, `{}`},
		"voice":        {`[]`, `{"voice":5}`},
		"language":     {`5`, `{"profanity":7}`, `{"profanity":"mirror","x":1}`},
		"persona-core": {`5`, `{}`, `["x"]`},
	} {
		if n.store.files[item] == "" {
			continue
		}
		d, e := n.store.read(item)
		mustOK(t, e)
		for _, data := range list {
			run(400, bad, Request{Op: "save", Item: item, Rev: sum(d.Full), Confirm: "save", Data: []byte(data)})
		}
	}
	d, e := n.store.read("rules")
	mustOK(t, e)
	rev := sum(d.Full)
	run(400, bad, Request{Op: "restore", Item: "rules", Rev: rev, Confirm: "restore", Data: []byte(`5`)})
	run(400, bad, Request{Op: "diff", Item: "rules", Data: []byte(`{}`)})
	run(400, bad, Request{Op: "mode", Item: "eco", Rev: rev, Confirm: "mode", Data: []byte(`"да"`)})
	for _, id := range []string{`"none"`, `"1798553600000000000-0123456789ab"`} {
		run(409, lost, Request{Op: "restore", Item: "rules", Rev: rev, Confirm: "restore", Data: []byte(id)})
		run(409, lost, Request{Op: "diff", Item: "rules", Data: []byte(id)})
	}
}
