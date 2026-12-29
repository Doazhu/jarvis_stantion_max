package main

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	nodeSpeaker   = "primary-speaker"
	nodeAux       = "aux-server"
	nodePanelPort = 18181
	nodeCacheTTL  = 10 * time.Second
	nodeBodyLimit = 32 << 10
	nodeMaxCount  = 1<<40 - 1
	nodeMaxSmall  = 1<<31 - 1
)

type nodeProbe struct {
	Type      string `json:"type"`
	URL       string `json:"url,omitempty"`
	TimeoutMS int    `json:"timeout_ms,omitempty"`
	Auth      string `json:"auth,omitempty"`
}
type nodeSpec struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Title     string    `json:"title"`
	Kind      string    `json:"kind"`
	Role      []string  `json:"role"`
	HostLabel string    `json:"host_label"`
	Probe     nodeProbe `json:"probe"`
}
type nodeConfig struct {
	Version int        `json:"version"`
	Nodes   []nodeSpec `json:"nodes"`
}
type nodeMetrics struct {
	CPU        *float64 `json:"cpu_pct"`
	RAMUsed    *int64   `json:"ram_used_mib"`
	RAMAvail   *int64   `json:"ram_avail_mib"`
	RAMTotal   *int64   `json:"ram_total_mib"`
	SwapFree   *int64   `json:"swap_free_mib"`
	SwapTotal  *int64   `json:"swap_total_mib"`
	Temp       *float64 `json:"temp_c"`
	TempSource string   `json:"temp_source"`
	Uptime     *int64   `json:"uptime_s"`
	Load       *float64 `json:"load"`
	DiskFree   *int64   `json:"disk_free_mib"`
	DiskTotal  *int64   `json:"disk_total_mib"`
	NetRX      *float64 `json:"net_rx_kib_s"`
	NetTX      *float64 `json:"net_tx_kib_s"`
}
type nodeService struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	PID     *int   `json:"pid"`
	Port    *int   `json:"port"`
	Health  string `json:"health"`
	Code    *int   `json:"http_code"`
	Latency *int   `json:"latency_ms"`
	RSS     *int64 `json:"rss_mib"`
	Uptime  *int64 `json:"uptime_s"`
}
type nodeView struct {
	ID        string        `json:"id"`
	Name      string        `json:"name"`
	Title     string        `json:"title"`
	Role      []string      `json:"role"`
	HostLabel string        `json:"host_label"`
	Kind      string        `json:"kind"`
	Status    string        `json:"status"`
	Reason    string        `json:"reason,omitempty"`
	Probe     string        `json:"probe"`
	Latency   *int          `json:"latency_ms"`
	SeenAt    int64         `json:"seen_at"`
	Metrics   nodeMetrics   `json:"metrics"`
	Services  []nodeService `json:"services"`
}

var nodeIDRx = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,31}$`)
var nodeLabelRx = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,62}$`)
var nodePathRx = regexp.MustCompile(`^/[A-Za-z0-9._/-]{0,63}$`)
var nodeHostRx = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+(local|lan|internal|ts\.net)$`)
var nodeServiceRx = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,31}$`)
var nodeTokenRx = regexp.MustCompile(`^[0-9a-fA-F]{64}\n?$`)
var nodeSharedNet = netip.MustParsePrefix("100.64.0.0/10")
var errNodeAddr = errors.New("адрес узла запрещён")

var nodeServices = []struct {
	key, id, title string
	port           int
}{
	{"bridge", "bridge", "quasar-bridge", 8443},
	{"router", "router", "jarvis-router", 8090},
	{"wake", "wake", "Wakeword", 8780},
	{"agent", "agent", "Агент панели", 0},
	{"ha", "ha", "Home Assistant", 8123},
	{"haSSH", "ha-tunnel", "Туннель HA", 18090},
	{"piper", "piper", "Piper", 18095},
	{"http", "piper-http", "Piper HTTP", 18095},
	{"ttsSSH", "tts-tunnel", "Туннель TTS", 18095},
	{"panel", "control-ui", "Jarvis Control", nodePanelPort},
	{"link", "control-tunnel", "Туннель панели", 18097},
}

func defaultNodes() nodeConfig {
	return nodeConfig{1, []nodeSpec{
		{"station", "station", "Станция", nodeSpeaker, []string{}, "station.local", nodeProbe{Type: "link"}},
		{"edge-01", "edge-01", "Доп. сервер 01", nodeAux, []string{"tts", "home-assistant", "control-ui", "tunnel"}, "edge-01.local", nodeProbe{Type: "local"}},
	}}
}

var errNodes = userError("nodes: неверная схема, проверьте имена и типы полей")

func parseNodes(b []byte) (nodeConfig, error) {
	var c nodeConfig
	if !requireExact(b, &c) {
		return nodeConfig{}, errNodes
	}
	if e := checkNodes(c); e != nil {
		return nodeConfig{}, e
	}
	return c, nil
}
func checkNodes(c nodeConfig) error {
	if c.Version != 1 {
		return userError("version: поддерживается только версия 1")
	}
	if len(c.Nodes) < 1 || len(c.Nodes) > 8 {
		return userError("nodes: допускается от 1 до 8 узлов")
	}
	seen := map[string]bool{}
	speakers, aux := 0, 0
	for i, n := range c.Nodes {
		field, text := checkNode(n)
		if field == "" && seen[n.ID] {
			field, text = "id", "повторяется"
		}
		if field == "" {
			want := "http"
			if n.Kind == nodeSpeaker {
				want = "link"
				speakers++
			} else if aux++; aux == 1 {
				want = "local"
			}
			switch {
			case speakers > 1:
				field, text = "kind", "допускается только один primary-speaker"
			case n.Probe.Type != want:
				field, text = "probe.type", "для этого узла нужен тип "+want
			default:
				field, text = checkProbe(n.Probe)
			}
		}
		if field != "" {
			return userError(fmt.Sprintf("nodes[%d].%s: %s", i, field, text))
		}
		seen[n.ID] = true
	}
	if speakers != 1 {
		return userError("nodes: нужен один primary-speaker")
	}
	if aux == 0 {
		return userError("nodes: нужен один aux-server с проверкой local")
	}
	return nil
}
func checkNode(n nodeSpec) (string, string) {
	switch {
	case !nodeIDRx.MatchString(n.ID):
		return "id", "от 2 до 32 символов: a-z, 0-9 и дефис"
	case !nodeIDRx.MatchString(n.Name):
		return "name", "от 2 до 32 символов: a-z, 0-9 и дефис"
	case !validNodeTitle(n.Title):
		return "title", "от 1 до 40 символов без управляющих знаков и угловых скобок"
	case n.Kind != nodeSpeaker && n.Kind != nodeAux:
		return "kind", "неизвестный тип узла"
	case n.Role == nil:
		return "role", "нужен список"
	case !nodeLabelRx.MatchString(n.HostLabel):
		return "host_label", "недопустимое имя хоста"
	}
	seen := map[string]bool{}
	for i, r := range n.Role {
		field := "role[" + strconv.Itoa(i) + "]"
		if !knownNodeRole(r) {
			return field, "неизвестная роль"
		}
		if seen[r] {
			return field, "повторяется"
		}
		seen[r] = true
	}
	return "", ""
}
func knownNodeRole(s string) bool {
	switch s {
	case "tts", "home-assistant", "control-ui", "tunnel":
		return true
	}
	return false
}
func validNodeTitle(s string) bool {
	n := utf8.RuneCountInString(s)
	return utf8.ValidString(s) && n <= 40 && strings.TrimSpace(s) != "" && !strings.ContainsAny(s, "<>") && !strings.ContainsFunc(s, unicode.IsControl)
}
func checkProbe(p nodeProbe) (string, string) {
	if p.Type != "http" {
		if p.URL != "" {
			return "probe.url", "допускается только для http"
		}
		if p.TimeoutMS != 0 {
			return "probe.timeout_ms", "допускается только для http"
		}
		if p.Auth != "" {
			return "probe.auth", "допускается только для http"
		}
		return "", ""
	}
	if s := checkNodeURL(p.URL); s != "" {
		return "probe.url", s
	}
	if p.TimeoutMS < 300 || p.TimeoutMS > 3000 {
		return "probe.timeout_ms", "от 300 до 3000"
	}
	if p.Auth != "" && p.Auth != "token" {
		return "probe.auth", "поддерживается только token"
	}
	return "", ""
}
func checkNodeURL(s string) string {
	u, e := url.Parse(s)
	if e != nil || u.Opaque != "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "нужен полный адрес http или https"
	}
	if u.User != nil || strings.ContainsAny(s, "?#@") {
		return "логин, параметры и фрагмент запрещены"
	}
	port, e := strconv.ParseUint(u.Port(), 10, 16)
	if e != nil || port == 0 {
		return "порт обязателен, от 1 до 65535"
	}
	if !nodePathRx.MatchString(u.EscapedPath()) || strings.Contains(u.Path, "..") {
		return "недопустимый путь"
	}
	host := u.Hostname()
	if a, e := netip.ParseAddr(host); e == nil {
		if !nodeAddrAllowed(a) {
			return "адрес вне разрешённых сетей"
		}
		if nodePanelTarget(a, uint16(port)) {
			return "это адрес самой панели"
		}
		return ""
	}
	if len(host) > 253 || !nodeHostRx.MatchString(strings.ToLower(host)) {
		return "нужен адрес частной сети или имя .local, .lan, .internal, .ts.net"
	}
	return ""
}
func nodeAddrAllowed(a netip.Addr) bool {
	if a.Zone() != "" {
		return false
	}
	a = a.Unmap()
	return a.IsLoopback() || a.IsPrivate() || nodeSharedNet.Contains(a)
}
func nodePanelTarget(a netip.Addr, port uint16) bool {
	return port == nodePanelPort && a.Unmap().IsLoopback()
}
func nodeDialControl(_, address string, _ syscall.RawConn) error {
	a, e := netip.ParseAddrPort(address)
	if e != nil || !nodeAddrAllowed(a.Addr()) || nodePanelTarget(a.Addr(), a.Port()) {
		return errNodeAddr
	}
	return nil
}

var nodeDialer = &net.Dialer{Control: nodeDialControl}
var nodeClient = &http.Client{
	Transport:     &http.Transport{Proxy: nil, DialContext: nodeDialer.DialContext, DisableKeepAlives: true, DisableCompression: true, MaxResponseHeaderBytes: nodeBodyLimit},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func nodeFloat(v any, lo, hi float64) *float64 {
	n, ok := v.(json.Number)
	if !ok {
		return nil
	}
	f, e := n.Float64()
	if e != nil || f < lo || f > hi {
		return nil
	}
	return &f
}
func nodeCount[T int | int64](v any, lo, hi float64) *T {
	f := nodeFloat(v, lo, hi)
	if f == nil {
		return nil
	}
	return new(T(*f))
}
func nodeMiB(v any, lo float64) *int64 {
	f := nodeFloat(v, lo, nodeMaxCount)
	if f == nil {
		return nil
	}
	n := int64(math.Round(*f / 1024))
	if *f > 0 {
		n = max(1, n)
	}
	return &n
}
func nodeObject(b []byte) (object, bool) {
	if !jsontext.Value(b).IsValid() {
		return nil, false
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	var v object
	return v, d.Decode(&v) == nil && v != nil
}
func rawNodeMetrics(m object) nodeMetrics {
	x := nodeMetrics{
		CPU:       nodeFloat(m["cpu"], 0, 100),
		RAMAvail:  nodeMiB(m["mem"], 0),
		RAMTotal:  nodeMiB(m["total"], 1),
		SwapFree:  nodeMiB(m["swap"], 0),
		SwapTotal: nodeMiB(m["swapTotal"], 0),
		Temp:      nodeFloat(m["temp"], -40, 130),
		Uptime:    nodeCount[int64](m["uptime"], 1, nodeMaxCount),
		Load:      nodeFloat(m["load"], 0, nodeMaxCount),
		DiskFree:  nodeCount[int64](m["disk"], 0, nodeMaxCount),
		DiskTotal: nodeCount[int64](m["diskTotal"], 1, nodeMaxCount),
		NetRX:     nodeFloat(m["rx"], 0, nodeMaxCount),
		NetTX:     nodeFloat(m["tx"], 0, nodeMaxCount),
	}
	if x.RAMTotal != nil && x.RAMAvail != nil && *x.RAMTotal >= *x.RAMAvail {
		x.RAMUsed = new(*x.RAMTotal - *x.RAMAvail)
	}
	if x.Temp != nil {
		x.TempSource = "soc"
		if m["battery"] == true {
			x.TempSource = "battery"
		}
	}
	return x
}
func rawNodeServices(m object, uptime *int64) []nodeService {
	out := []nodeService{}
	all, _ := m["services"].(map[string]any)
	for _, k := range nodeServices {
		v, found := all[k.key]
		if !found {
			continue
		}
		r, _ := v.(map[string]any)
		s := nodeService{ID: k.id, Title: k.title, Health: "unknown"}
		if k.port > 0 {
			s.Port = new(k.port)
		}
		if ok, known := r["ok"].(bool); known {
			s.Health = "down"
			if ok {
				s.Health = "ok"
			}
		}
		s.PID = nodeCount[int](r["pid"], 1, nodeMaxSmall)
		s.Code = nodeCount[int](r["http"], 100, 599)
		s.Latency = nodeCount[int](r["ms"], 0, nodeMaxSmall)
		s.RSS = nodeMiB(r["rss"], 1)
		if s.PID != nil && uptime != nil {
			s.Uptime = nodeCount[int64](r["uptime"], 0, nodeMaxCount)
		}
		out = append(out, s)
	}
	return out
}
func nodeStatus(services []nodeService) string {
	for _, s := range services {
		if s.Health != "ok" {
			return "degraded"
		}
	}
	return "online"
}
func rawNode(b []byte) nodeView {
	v := nodeView{SeenAt: clockNow()}
	m, ok := nodeObject(b)
	if !ok {
		v.Status, v.Reason = "degraded", "bad_payload"
		return v
	}
	v.Metrics = rawNodeMetrics(m)
	v.Services = rawNodeServices(m, v.Metrics.Uptime)
	v.Status = nodeStatus(v.Services)
	return v
}
func boardNodes(cfg nodeConfig, station json.RawMessage, online bool, stationMS int, local object, probes map[string]nodeView) []nodeView {
	out := make([]nodeView, 0, len(cfg.Nodes))
	for _, n := range cfg.Nodes {
		v := nodeView{Status: "offline", Reason: "no_data"}
		switch n.Probe.Type {
		case "link":
			v.Reason = "unreachable"
			if online {
				v = rawNode(station)
				if stationMS > 0 {
					v.Latency = new(stationMS)
				}
			}
		case "local":
			if local != nil {
				b, _ := json.Marshal(local)
				v = rawNode(b)
			}
		case "http":
			if p, ok := probes[n.ID]; ok {
				v = p
			}
		}
		v.ID, v.Name, v.Title, v.Kind = n.ID, n.Name, n.Title, n.Kind
		v.HostLabel, v.Probe = n.HostLabel, n.Probe.Type
		v.Role = append([]string{}, n.Role...)
		v.Services = append([]nodeService{}, v.Services...)
		out = append(out, v)
	}
	return out
}

type probeEntry struct {
	until time.Time
	view  nodeView
}
type prober struct {
	mu     sync.Mutex
	cache  map[string]probeEntry
	done   chan struct{}
	tokens string
}

func (p *prober) latest(cfg nodeConfig, wait time.Duration) map[string]nodeView {
	var list []nodeSpec
	for _, n := range cfg.Nodes {
		if n.Probe.Type == "http" {
			list = append(list, n)
		}
	}
	p.mu.Lock()
	done := p.done
	if done == nil {
		done = make(chan struct{})
		p.done = done
		go func() {
			defer func() {
				_ = recover()
				p.mu.Lock()
				p.done = nil
				p.mu.Unlock()
				close(done)
			}()
			p.collect(cfg)
		}()
	}
	fresh := false
	for _, n := range list {
		if _, ok := p.cache[probeKey(n)]; !ok {
			fresh = true
		}
	}
	p.mu.Unlock()
	if fresh {
		select {
		case <-done:
		case <-time.After(wait):
		}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	out := map[string]nodeView{}
	for _, n := range list {
		v := nodeView{Status: "offline", Reason: "pending"}
		if c, ok := p.cache[probeKey(n)]; ok {
			v = c.view
		}
		out[n.ID] = v
	}
	return out
}

func (p *prober) collect(cfg nodeConfig) map[string]nodeView {
	out := map[string]nodeView{}
	keep := map[string]bool{}
	var due []nodeSpec
	p.mu.Lock()
	for _, n := range cfg.Nodes {
		if n.Probe.Type != "http" {
			continue
		}
		key := probeKey(n)
		keep[key] = true
		if c, ok := p.cache[key]; ok && time.Now().Before(c.until) {
			out[n.ID] = c.view
			continue
		}
		due = append(due, n)
	}
	for k := range p.cache {
		if !keep[k] {
			delete(p.cache, k)
		}
	}
	p.mu.Unlock()
	views := make([]nodeView, len(due))
	var wg sync.WaitGroup
	for i, n := range due {
		wg.Go(func() { views[i] = p.probe(n) })
	}
	wg.Wait()
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.cache == nil {
		p.cache = map[string]probeEntry{}
	}
	for i, n := range due {
		key := probeKey(n)
		if views[i].SeenAt == 0 {
			views[i].SeenAt = p.cache[key].view.SeenAt
		}
		p.cache[key] = probeEntry{time.Now().Add(nodeCacheTTL), views[i]}
		out[n.ID] = views[i]
	}
	return out
}
func probeKey(n nodeSpec) string { return n.ID + "\x00" + n.Probe.URL + "\x00" + n.Probe.Auth }
func probeFailure(e error) nodeView {
	v := nodeView{Status: "offline", Reason: "unreachable"}
	var t net.Error
	if errors.Is(e, context.DeadlineExceeded) || (errors.As(e, &t) && t.Timeout()) {
		v.Reason = "timeout"
	}
	return v
}
func readNodeToken(dir, id string) string {
	if dir == "" {
		return ""
	}
	b, e := safeRead(dir+"/"+id+".token", 65, 0600)
	if e != nil || !nodeTokenRx.Match(b) {
		return ""
	}
	return string(b[:64])
}
func (p *prober) probe(n nodeSpec) nodeView {
	if n.Probe.Auth == "" {
		return probeNode(n.Probe, "")
	}
	token := readNodeToken(p.tokens, n.ID)
	if token == "" {
		return nodeView{Status: "offline", Reason: "no_token"}
	}
	return probeNode(n.Probe, token)
}
func probeNode(p nodeProbe, token string) nodeView {
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(p.TimeoutMS)*time.Millisecond)
	defer cancel()
	q, e := http.NewRequestWithContext(ctx, http.MethodGet, p.URL, nil)
	if e != nil {
		return probeFailure(e)
	}
	q.Header.Set("Accept", "application/json")
	if token != "" {
		q.Header.Set("Authorization", "Bearer "+token)
	}
	start := time.Now()
	r, e := nodeClient.Do(q)
	if e != nil {
		return probeFailure(e)
	}
	defer r.Body.Close()
	ms := max(1, int(time.Since(start).Milliseconds()))
	v := nodeView{Status: "degraded", Latency: &ms, SeenAt: clockNow()}
	if r.StatusCode < 200 || r.StatusCode > 299 {
		v.Reason = "http_" + strconv.Itoa(r.StatusCode)
		return v
	}
	b, e := io.ReadAll(io.LimitReader(r.Body, nodeBodyLimit+1))
	if e != nil {
		if f := probeFailure(e); f.Reason == "timeout" {
			return f
		}
		v.Reason = "bad_payload"
		return v
	}
	if !looksJSON(r.Header.Get("Content-Type"), b) {
		v.Status, v.Reason = "online", "health_only"
		return v
	}
	if len(b) <= nodeBodyLimit && plainHealth(b) {
		v.Status, v.Reason = "online", "health_only"
		return v
	}
	if len(b) > nodeBodyLimit || !readRemoteNode(b, &v) {
		v.Status, v.Reason = "degraded", "bad_payload"
	}
	return v
}
func looksJSON(kind string, b []byte) bool {
	b = bytes.TrimSpace(b)
	if len(b) == 0 {
		return false
	}
	kind, _, _ = strings.Cut(strings.ToLower(kind), ";")
	kind = strings.TrimSpace(kind)
	return b[0] == '{' || b[0] == '[' || kind == "application/json" || strings.HasSuffix(kind, "+json")
}
func plainHealth(b []byte) bool {
	m, ok := nodeObject(b)
	if !ok || m["metrics"] != nil || m["services"] != nil {
		return false
	}
	s, has := m["status"]
	if !has {
		return m["ok"] == true
	}
	t, _ := s.(string)
	switch strings.ToLower(t) {
	case "ok", "healthy", "up", "pass":
		return m["ok"] != false
	}
	return false
}
func readRemoteNode(b []byte, v *nodeView) bool {
	m, ok := nodeObject(b)
	if !ok || (m["status"] != "online" && m["status"] != "degraded") {
		return false
	}
	metrics, ok := m["metrics"].(map[string]any)
	if !ok && m["metrics"] != nil {
		return false
	}
	services, ok := m["services"].([]any)
	if !ok && m["services"] != nil {
		return false
	}
	v.Metrics = remoteNodeMetrics(metrics)
	v.Services = remoteNodeServices(services)
	v.Status = nodeStatus(v.Services)
	if m["status"] == "degraded" {
		v.Status = "degraded"
	}
	return true
}
func remoteNodeMetrics(m object) nodeMetrics {
	size := func(k string) *int64 { return nodeCount[int64](m[k], 0, nodeMaxCount) }
	x := nodeMetrics{
		CPU:       nodeFloat(m["cpu_pct"], 0, 100),
		RAMUsed:   size("ram_used_mib"),
		RAMAvail:  size("ram_avail_mib"),
		RAMTotal:  size("ram_total_mib"),
		SwapFree:  size("swap_free_mib"),
		SwapTotal: size("swap_total_mib"),
		Temp:      nodeFloat(m["temp_c"], -40, 130),
		Uptime:    size("uptime_s"),
		Load:      nodeFloat(m["load"], 0, nodeMaxCount),
		DiskFree:  size("disk_free_mib"),
		DiskTotal: size("disk_total_mib"),
		NetRX:     nodeFloat(m["net_rx_kib_s"], 0, nodeMaxCount),
		NetTX:     nodeFloat(m["net_tx_kib_s"], 0, nodeMaxCount),
	}
	if s, _ := m["temp_source"].(string); x.Temp != nil && (s == "soc" || s == "battery") {
		x.TempSource = s
	}
	return x
}
func remoteNodeServices(rows []any) []nodeService {
	out := []nodeService{}
	seen := map[string]bool{}
	for _, row := range rows {
		m, _ := row.(map[string]any)
		name, _ := m["name"].(string)
		if !nodeServiceRx.MatchString(name) || seen[name] {
			continue
		}
		if len(out) == 16 {
			break
		}
		seen[name] = true
		s := nodeService{ID: name, Title: name, Health: "unknown"}
		if h, _ := m["health"].(string); h == "ok" || h == "down" {
			s.Health = h
		}
		s.PID = nodeCount[int](m["pid"], 1, nodeMaxSmall)
		s.Port = nodeCount[int](m["port"], 1, 65535)
		s.Latency = nodeCount[int](m["latency_ms"], 0, nodeMaxSmall)
		s.RSS = nodeCount[int64](m["rss_mib"], 0, nodeMaxCount)
		s.Uptime = nodeCount[int64](m["uptime_s"], 0, nodeMaxCount)
		out = append(out, s)
	}
	return out
}
