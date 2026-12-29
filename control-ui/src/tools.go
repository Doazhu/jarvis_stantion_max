package main

import (
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"time"
)

const toolsLimit = 32 << 10

var errOldRouter = userError("Нужен новый роутер")
var errOldAgent = userError("Нужен новый агент Станции")
var errRouterDown = userError("Роутер не отвечает. Проверьте службу router")
var errToolsBad = userError("Роутер вернул непонятный ответ об инструментах")
var toolNameRx = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,31}$`)
var toolCodeRx = regexp.MustCompile(`^[0-9]{3}$`)
var toolErrorRx = regexp.MustCompile(`^[\p{L}\p{N} .,:;()«»_-]{0,160}$`)
var toolAddrRx = regexp.MustCompile(`[0-9]+\.[0-9]+\.[0-9]+`)

type toolSwitch struct {
	Enabled bool `json:"enabled"`
}
type toolHome struct {
	Enabled  bool `json:"enabled"`
	OK       bool `json:"ok"`
	Entities int  `json:"entities"`
	Limit    int  `json:"limit"`
	Latency  *int `json:"latency_ms"`
}
type toolNotes struct {
	Enabled   bool `json:"enabled"`
	Notes     int  `json:"notes"`
	Shopping  int  `json:"shopping"`
	Reminders int  `json:"reminders"`
}
type toolServers struct {
	Enabled bool     `json:"enabled"`
	Restart []string `json:"restart"`
}
type toolMCP struct {
	Enabled bool              `json:"enabled"`
	Servers []json.RawMessage `json:"servers"`
}
type toolPin struct {
	Mode    string `json:"mode"`
	Pending bool   `json:"pending"`
	Action  string `json:"action"`
	Code    string `json:"code,omitempty"`
	Expires *int64 `json:"expires_at"`
	Locked  *int64 `json:"locked_until"`
}
type toolsView struct {
	Configured bool        `json:"configured"`
	Error      string      `json:"error"`
	Home       toolHome    `json:"home_assistant"`
	Web        toolSwitch  `json:"web"`
	Notes      toolNotes   `json:"notes"`
	Servers    toolServers `json:"servers"`
	Sounds     toolSwitch  `json:"sounds"`
	Briefing   toolSwitch  `json:"briefing"`
	MCP        toolMCP     `json:"mcp"`
	Pin        toolPin     `json:"pin"`
}
type toolLink struct {
	Name    string `json:"name"`
	Enabled *bool  `json:"enabled,omitempty"`
	OK      *bool  `json:"ok,omitempty"`
	Tools   *int   `json:"tools,omitempty"`
	Latency *int   `json:"latency_ms,omitempty"`
}

func toolNames(list []string) []string {
	out := []string{}
	for _, s := range list {
		if toolNameRx.MatchString(s) && len(out) < 16 {
			out = append(out, s)
		}
	}
	return out
}
func toolLinks(list []json.RawMessage) []json.RawMessage {
	out := []json.RawMessage{}
	for _, b := range list {
		var name string
		var v toolLink
		var safe any
		switch {
		case json.Unmarshal(b, &name) == nil && toolNameRx.MatchString(name):
			safe = name
		case json.Unmarshal(b, &v) == nil && toolNameRx.MatchString(v.Name):
			safe = v
		default:
			continue
		}
		if len(out) < 16 {
			b, _ = json.Marshal(safe)
			out = append(out, b)
		}
	}
	return out
}
func readTools(b []byte, now time.Time) (toolsView, bool) {
	var v toolsView
	var seen struct {
		Configured *bool `json:"configured"`
	}
	if json.Unmarshal(b, &seen) != nil || seen.Configured == nil || json.Unmarshal(b, &v) != nil {
		return toolsView{}, false
	}
	if !toolErrorRx.MatchString(v.Error) || toolAddrRx.MatchString(v.Error) || !safeText(v.Error) {
		v.Error = "ошибка настройки"
	}
	v.Servers.Restart = toolNames(v.Servers.Restart)
	v.MCP.Servers = toolLinks(v.MCP.Servers)
	p := &v.Pin
	if p.Mode != "panel" && p.Mode != "spoken" {
		p.Mode = ""
	}
	live := p.Pending && (p.Expires == nil || *p.Expires > now.Unix())
	if !live {
		p.Pending, p.Action, p.Expires = false, "", nil
	}
	if !toolNameRx.MatchString(p.Action) {
		p.Action = ""
	}
	if !live || p.Mode != "panel" || p.Expires == nil || !toolCodeRx.MatchString(p.Code) {
		p.Code = ""
	}
	return v, true
}
func (n *Node) remoteTools() Reply {
	r := n.call(Request{Op: "tools"})
	if r.Error == errLimits.Error() {
		return outcome(errOldAgent)
	}
	return r
}
func (n *Node) tools() Reply {
	if !socketReady() {
		return outcome(errRouterDown)
	}
	r, e := unixClient.Get("http://control.internal/tools")
	if e != nil {
		return outcome(errRouterDown)
	}
	defer r.Body.Close()
	if r.StatusCode == http.StatusNotFound {
		return outcome(errOldRouter)
	}
	b, e := io.ReadAll(io.LimitReader(r.Body, toolsLimit+1))
	if e != nil || r.StatusCode != http.StatusOK || len(b) > toolsLimit {
		return outcome(errToolsBad)
	}
	v, ok := readTools(b, n.store.now())
	if !ok {
		return outcome(errToolsBad)
	}
	return done(v)
}
