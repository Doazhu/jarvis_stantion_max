package main

import (
	"encoding/json"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

func routerTest(t *testing.T, h http.HandlerFunc) {
	d, e := os.MkdirTemp("/tmp", "jc")
	mustOK(t, e)
	old := routerSocket
	routerSocket = d + "/s"
	l, e := net.Listen("unix", routerSocket)
	mustOK(t, e)
	mustOK(t, os.Chmod(routerSocket, 0600))
	s := &http.Server{Handler: h}
	go s.Serve(l)
	t.Cleanup(func() {
		s.Close()
		unixClient.CloseIdleConnections()
		routerSocket = old
		os.RemoveAll(d)
	})
}
func TestToolsProxy(t *testing.T) {
	now := time.Now()
	body, status := "", 200
	routerTest(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.Host != "control.internal" || r.URL.Path != "/tools" || r.URL.RawQuery != "" {
			t.Error("неверный запрос к роутеру")
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	})
	station := envTest(t)
	h := hubTest(t, station)
	ask := func() Reply { return h.handle(Request{Op: "tools"}) }
	b, e := json.Marshal(sampleTools(now))
	mustOK(t, e)
	body = string(b)
	r := ask()
	var got, want any
	mustOK(t, json.Unmarshal(r.Data, &got))
	mustOK(t, json.Unmarshal(b, &want))
	x, _ := json.Marshal(got)
	y, _ := json.Marshal(want)
	expect(t, r.OK && string(x) == string(y))
	status = 404
	r = ask()
	expect(t, !r.OK && r.Error == "Нужен новый роутер")
	for _, c := range []struct {
		code int
		text string
	}{{500, body}, {200, ""}, {200, "null"}, {200, "[]"}, {200, "{}"}, {200, `{"configured":"да"}`}, {200, `{"configured":true}` + strings.Repeat(" ", toolsLimit)}, {302, body}} {
		status, body = c.code, c.text
		r = ask()
		expect(t, !r.OK && r.Error == string(errToolsBad))
	}
	mustOK(t, os.Chmod(routerSocket, 0666))
	expect(t, ask().Error == string(errRouterDown))
	mustOK(t, os.Chmod(routerSocket, 0600))
	routerSocket += "-none"
	expect(t, ask().Error == string(errRouterDown))
	h.remote = func(Request) Reply { return outcome(errLimits) }
	expect(t, ask().Error == "Нужен новый агент Станции")
	h.remote = nil
	expect(t, ask().Error == errUnavailable.Error())
}
func TestToolsFilter(t *testing.T) {
	now := time.Unix(1798553600, 0)
	read := func(s string) (toolsView, string) {
		v, ok := readTools([]byte(s), now)
		expect(t, ok)
		b, e := json.Marshal(v)
		mustOK(t, e)
		return v, string(b)
	}
	_, s := read(`{"configured":true,"error":"","token":"тайна","home_assistant":{"enabled":true,"ok":true,"entities":3,"limit":24,"latency_ms":18,"names":["тайна"]},"notes":{"enabled":true,"notes":1,"items":["тайна"]},
		"servers":{"enabled":true,"restart":["tts","тайна","../x"]},"mcp":{"enabled":true,"servers":["local",{"name":"files","ok":true,"url":"тайна"},{"name":"тайна"},5,null]}}`)
	expect(t, !strings.Contains(s, "тайна") && strings.Contains(s, `"restart":["tts"]`) && strings.Contains(s, `"servers":["local",{"name":"files","ok":true}]`))
	_, s = read(`{"configured":false}`)
	expect(t, strings.Contains(s, `"restart":[]`) && strings.Contains(s, `"servers":[]`) && !strings.Contains(s, `"code"`))
	pin := func(s string) toolPin {
		v, _ := read(`{"configured":true,"pin":` + s + `}`)
		return v.Pin
	}
	p := pin(`{"mode":"panel","pending":true,"action":"restart_tts","code":"417","expires_at":1798553601}`)
	expect(t, p.Pending && p.Code == "417" && p.Action == "restart_tts" && *p.Expires == now.Unix()+1)
	for _, c := range []string{
		`{"mode":"spoken","pending":true,"code":"417","expires_at":1798553601}`,
		`{"mode":"panel","pending":true,"code":"417","expires_at":1798553600}`,
		`{"mode":"panel","pending":false,"code":"417","expires_at":1798553700}`,
		`{"mode":"panel","pending":true,"code":"417"}`,
		`{"mode":"panel","pending":true,"code":"4170","expires_at":1798553700}`,
		`{"mode":"other","pending":true,"code":"417","expires_at":1798553700}`,
	} {
		expect(t, pin(c).Code == "")
	}
	p = pin(`{"mode":"panel","pending":false,"locked_until":1798554000}`)
	expect(t, *p.Locked == 1798554000 && p.Expires == nil)
	for text, want := range map[string]string{"неверное поле web.timeout_ms": "неверное поле web.timeout_ms", "open /data/x": "ошибка настройки", "нет связи с 10." + "0.0.1": "ошибка настройки", `"ключ"`: "ошибка настройки"} {
		b, _ := json.Marshal(object{"configured": true, "error": text})
		v, _ := read(string(b))
		expect(t, v.Error == want)
	}
}
