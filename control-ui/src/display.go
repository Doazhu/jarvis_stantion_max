package main

import (
	"encoding/base64"
	"encoding/json"
	options "jarviscontrol/opt"
	"jarviscontrol/panel"
	"math"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"time"
)

const (
	panelInput  = 24 << 10
	screenPath  = "/dev/graphics/fb4"
	ringPath    = "/dev/graphics/fb5"
	panelSDK    = "com.yandex.io.sdk"
	weatherName = "/weather.json"
)

type hardware struct {
	Screen    string `json:"screen"`
	Ring      string `json:"ring"`
	Present   bool   `json:"present"`
	Owner     string `json:"owner"`
	Exclusive bool   `json:"exclusive"`
	Writer    bool   `json:"writer"`
}
type weatherData struct {
	Temp      float64 `json:"temp_c"`
	Condition string  `json:"condition"`
	At        int64   `json:"at"`
}
type voiceMark struct {
	At  int64  `json:"at"`
	TTS string `json:"tts"`
}
type stationState struct {
	Bridge *Live    `json:"bridge"`
	Meta   *Private `json:"meta"`
	Mic    bool     `json:"mic"`
	Audio  struct {
		State int  `json:"state"`
		Mute  bool `json:"mute"`
	} `json:"audio"`
	Services map[string]struct {
		OK bool `json:"ok"`
	} `json:"services"`
	Model    string       `json:"model"`
	Weather  *weatherData `json:"weather"`
	Voice    *voiceMark   `json:"last_voice"`
	Hardware *hardware    `json:"hardware"`
}
type stationView struct {
	at     time.Time
	online bool
	state  stationState
}
type panelMemory struct {
	rev, source, notice string
	configured          bool
	config              panel.Config
}

var modelRx = regexp.MustCompile(`^[A-Za-z0-9._/-]{1,60}$`)
var liveStates = []string{"idle", "night", "guest", "mute", "fallback", "error"}

var errPanel = userError("Схема display и ring: лишнее, пропущенное или неверное поле")

func decodePanel(b []byte) (panel.Config, error) {
	var c panel.Config
	if !requireExact(b, &c) {
		return c, errPanel
	}
	if e := c.Validate(); e != nil {
		return c, userError(e.Error())
	}
	return c, nil
}
func displayDoc(b []byte) (panelMemory, error) {
	o, e := options.Parse(b, options.All)
	if e != nil {
		return panelMemory{}, userError("Файл настроек Станции не прошёл проверку")
	}
	m := panelMemory{configured: hasKeys(o), config: panel.Default(o.Preview.Clock, o.Preview.Ring, o.Preview.Brightness, o.Night.Brightness, o.Night.Start, o.Night.End)}
	base := m.config
	var bad []string
	if o.Display != nil {
		if c, e := decodePanel(packed(object{"display": o.Display, "ring": base.Ring})); e == nil {
			m.config.Display = c.Display
		} else {
			bad = append(bad, "display")
		}
	}
	if o.Ring != nil {
		if c, e := decodePanel(packed(object{"display": base.Display, "ring": o.Ring})); e == nil {
			m.config.Ring = c.Ring
		} else {
			bad = append(bad, "ring")
		}
	}
	if len(bad) > 0 {
		m.notice = "В файле ошибка в " + strings.Join(bad, " и ") + ". Показаны значения по умолчанию, сохранение заменит этот раздел"
	}
	return m, nil
}
func hasKeys(o options.Config) bool { return o.Display != nil || o.Ring != nil }
func hasPanel(b []byte) bool {
	o, e := options.Parse(b, options.All)
	return e != nil || hasKeys(o)
}
func movePanel(old, from []byte) ([]byte, error) {
	o, e := options.Parse(old, options.All)
	if e != nil {
		return nil, errInvalid
	}
	var past options.Config
	if from != nil {
		if past, e = options.Parse(from, options.All); e != nil {
			return nil, errInvalid
		}
		if d, e := displayDoc(from); e != nil || d.notice != "" {
			return nil, userError("В снимке неверные настройки экрана. Файл не изменён")
		}
	}
	if !hasKeys(o) && !hasKeys(past) {
		return old, nil
	}
	o.Display, o.Ring = past.Display, past.Ring
	b := packed(o)
	if _, e = options.Parse(b, options.All); e != nil {
		return nil, errInvalid
	}
	return b, nil
}
func patchDisplay(old, input []byte) ([]byte, error) {
	c, e := decodePanel(input)
	if e != nil {
		return nil, e
	}
	o, e := options.Parse(old, options.All)
	if e != nil {
		return nil, errInvalid
	}
	o.Display, _ = json.Marshal(c.Display)
	o.Ring, _ = json.Marshal(c.Ring)
	b := packed(o)
	if _, e = options.Parse(b, options.All); e != nil {
		return nil, userError("Настройки экрана не помещаются в файл 16 КиБ. Уменьшите словарь или кадры")
	}
	return b, nil
}
func panelReady() error {
	m, e := private("meta", nil)
	if e != nil {
		return userError("Маршрутизатор на Станции не отвечает. Файл не изменён")
	}
	if !m.PanelExt {
		return userError("Маршрутизатор на Станции ещё не понимает display и ring. Обновите его. Файл не изменён")
	}
	return nil
}

func saveRequest(b []byte) (Request, error) {
	var x struct {
		Rev    string          `json:"rev"`
		Config json.RawMessage `json:"config"`
		Reset  bool            `json:"reset"`
	}
	if !strict(b, &x) || len(x.Rev) != 64 || strings.Trim(x.Rev, "0123456789abcdef") != "" || x.Reset == (len(x.Config) > 0) {
		return Request{}, errInvalid
	}
	if x.Reset {
		return Request{Op: "reset", Item: "display", Rev: x.Rev, Confirm: "reset"}, nil
	}
	if _, e := decodePanel(x.Config); e != nil {
		return Request{}, e
	}
	return Request{Op: "save", Item: "display", Rev: x.Rev, Data: x.Config, Confirm: "save"}, nil
}

type previewInput struct {
	state       string
	frames, fps int
	draft       *panel.Config
}

func parsePreview(b []byte) (previewInput, error) {
	var x struct {
		State  string          `json:"state"`
		Frames *int            `json:"frames"`
		FPS    *int            `json:"fps"`
		Draft  json.RawMessage `json:"draft"`
	}
	v := previewInput{frames: 1, fps: panel.MaxFPS}
	if len(b) > panelInput || !strict(b, &x) {
		return v, errInvalid
	}
	if !slices.Contains(panel.Names, x.State) {
		return v, userError("state: допустимо " + strings.Join(panel.Names, ", "))
	}
	v.state = x.State
	if x.Frames != nil {
		v.frames = *x.Frames
	}
	if x.FPS != nil {
		v.fps = *x.FPS
	}
	if v.frames < 1 || v.frames > 24 || v.fps < 1 || v.fps > panel.MaxFPS {
		return v, userError("frames: от 1 до 24, fps: от 1 до 10")
	}
	if len(x.Draft) > 0 {
		c, e := decodePanel(x.Draft)
		if e != nil {
			return v, e
		}
		v.draft = &c
	}
	return v, nil
}

func (n *Node) keepPanel(r Reply) bool {
	var x struct {
		Rev        string          `json:"rev"`
		Value      json.RawMessage `json:"value"`
		Configured bool            `json:"configured"`
		Notice     string          `json:"notice"`
	}
	if !r.OK || json.Unmarshal(r.Data, &x) != nil {
		return false
	}
	c, e := decodePanel(x.Value)
	if e != nil {
		return false
	}
	n.panel = panelMemory{rev: x.Rev, source: "station", configured: x.Configured, notice: x.Notice, config: c}
	n.cache["display-doc"] = cached{time.Now().Add(5 * time.Second), r}
	return true
}
func (n *Node) loadPanel() panelMemory {
	r := n.cache["display-doc"]
	if time.Now().Before(r.until) && r.result.OK {
		return n.panel
	}
	if !time.Now().Before(r.until) {
		r.result = n.call(Request{Op: "read", Item: "display"})
		if n.keepPanel(r.result) {
			return n.panel
		}
		if r.result.OK {
			r.result = outcome(errInvalid)
		}
		n.cache["display-doc"] = cached{time.Now().Add(5 * time.Second), r.result}
	}
	m := n.panel
	m.rev, m.source, m.notice = "", "memory", r.result.Error
	if n.panel.source == "" {
		m.source, m.config = "default", panel.Default("#ECF3FF", "#58C9BB", 35, 12, "23:00", "07:00")
	}
	return m
}
func (n *Node) view() stationView {
	if time.Since(n.seen.at) > 10*time.Second {
		n.board()
	}
	return n.seen
}
func (v stationView) hardware() hardware {
	if v.online && v.state.Hardware != nil {
		return *v.state.Hardware
	}
	return hardware{Screen: "fb4", Ring: "fb5"}
}
func (n *Node) displayConfig() Reply {
	m, v := n.loadPanel(), n.view()
	return done(object{"rev": m.rev, "configured": m.configured, "source": m.source, "notice": m.notice, "config": m.config, "hardware": v.hardware(), "hardware_active": false,
		"capabilities": object{
			"output_modes": panel.Modes, "scenes": panel.Scenes, "patterns": panel.Patterns, "states": panel.Names, "live_states": liveStates, "ticker_fields": panel.Fields, "fonts": panel.Fonts, "level_styles": panel.Styles,
			"sources": object{"weather": v.state.Weather != nil, "audio_level": false},
			"limits":  object{"width": panel.Width, "height": panel.Height, "segments": panel.Segments, "frames": panel.MaxFrames, "palette": panel.MaxPalette, "fps": panel.MaxFPS, "text": panel.MaxText, "night_max_pct": panel.NightCeiling, "preview_frames": 24},
		}})
}

func (v stationView) current(now time.Time) (string, string) {
	s := v.state
	switch {
	case !v.online:
		return "error", "offline"
	case s.Bridge == nil || s.Meta == nil || !s.Mic || !s.Services["router"].OK:
		return "error", "live"
	case s.Voice != nil && s.Voice.TTS == "yandex_fallback" && now.Unix()-s.Voice.At >= 0 && now.Unix()-s.Voice.At < 20:
		return "fallback", "live"
	case s.Audio.Mute:
		return "mute", "live"
	case s.Meta.Mode == "guest":
		return "guest", "live"
	case s.Meta.Mode == "night":
		return "night", "live"
	}
	return "idle", "live"
}
func (v stationView) input(state string, now time.Time) panel.Input {
	s := v.state
	in := panel.Input{State: state, At: now, Night: s.Meta != nil && (s.Meta.Night || s.Meta.Mode == "night"), Model: s.Model}
	if s.Bridge != nil && s.Bridge.External != nil {
		in.Voice = "Яндекс"
		if *s.Bridge.External {
			in.Voice = "Piper"
		}
	}
	if v.online {
		in.Spotify = map[int]string{0: "нет", 2: "пауза", 3: "играет"}[s.Audio.State]
	}
	if s.Weather != nil {
		in.Sky = panel.Sky{OK: true, Temp: int(math.Round(s.Weather.Temp)), Condition: s.Weather.Condition}
	}
	return in
}
func frameJSON(f panel.Frame) object {
	enc := base64.StdEncoding
	return object{"source": f.Source, "night": f.Night, "level_source": f.Level, "refresh_ms": f.RefreshMS,
		"screen": object{"width": panel.Width, "height": panel.Height, "format": "rgb888", "encoding": "base64", "data": enc.EncodeToString(f.Screen[:]), "scene": f.Scene, "data_status": f.Data, "brightness_pct": f.ScreenPct},
		"ring":   object{"segments": panel.Segments, "format": "rgb888", "encoding": "base64", "data": enc.EncodeToString(f.Ring[:]), "pattern": f.Pattern, "brightness_pct": f.RingPct}}
}

type screenMemory struct {
	at, start  time.Time
	state      string
	config     panel.Config
	last, from panel.Frame
}

func (m *screenMemory) next(c panel.Config, f panel.Frame, state string, now time.Time) panel.Frame {
	gap := now.Sub(m.at)
	switch {
	case m.at.IsZero() || gap < 0 || gap > 2500*time.Millisecond:
		m.start = time.Time{}
	case state != m.state || f.Night != m.last.Night || f.Scene != m.last.Scene || !reflect.DeepEqual(c, m.config):
		m.start, m.from = now, m.last
	}
	if !m.start.IsZero() {
		f = panel.Blend(c, m.from, f, now.Sub(m.start))
	}
	m.at, m.state, m.config, m.last = now, state, c, f
	return f
}
func (n *Node) liveFrame() Reply {
	m, v, now := n.loadPanel(), n.view(), n.store.now()
	state, origin := v.current(now)
	in := v.input(state, now)
	in.Phase = time.Duration(now.UnixMilli()%3_600_000) * time.Millisecond
	out := frameJSON(n.shown.next(m.config, panel.Render(m.config, in), state, now))
	out["ts_ms"], out["state"], out["state_source"] = now.UnixMilli(), state, origin
	out["output_mode"], out["config_source"], out["config_rev"] = m.config.Display.Mode, m.source, m.rev
	out["hardware"], out["hardware_active"] = v.hardware(), false
	return done(out)
}
func (n *Node) previewState(b []byte) Reply {
	x, e := parsePreview(b)
	if e != nil {
		return outcome(e)
	}
	m, v, now := n.loadPanel(), n.view(), n.store.now()
	c, origin := m.config, m.source
	if x.draft != nil {
		c, origin = *x.draft, "draft"
	}
	saved := c.Display.Mode
	if saved == panel.Native {
		c.Display.Mode = panel.Preview
	}
	list := make([]object, x.frames)
	for i := range list {
		step := time.Duration(i) * time.Second / time.Duration(x.fps)
		in := v.input(x.state, now.Add(step))
		in.Phase = step
		list[i] = frameJSON(panel.Render(c, in))
	}
	return done(object{"ts_ms": now.UnixMilli(), "state": x.state, "state_source": "preview", "output_mode": saved, "config_source": origin, "fps": x.fps, "frames": list, "hardware": v.hardware(), "hardware_active": false})
}

func readWeather(path string, now time.Time) *weatherData {
	b, e := safeRead(path, 1024, 0600)
	var w weatherData
	if e != nil || !strict(b, &w) || !panel.KnownCondition(w.Condition) || w.Temp < -90 || w.Temp > 70 || now.Unix()-w.At > 3*3600 || w.At-now.Unix() > 300 {
		return nil
	}
	return &w
}
func panelOwner() hardware {
	h := hardware{Screen: "fb4", Ring: "fb5"}
	a, e1 := os.Stat(screenPath)
	b, e2 := os.Stat(ringPath)
	h.Present = e1 == nil && e2 == nil && a.Mode()&os.ModeCharDevice != 0 && b.Mode()&os.ModeCharDevice != 0
	for _, pid := range procList() {
		name, _, _ := strings.Cut(string(cmdline(pid)), "\x00")
		if name != panelSDK && !strings.HasPrefix(name, panelSDK+":") {
			continue
		}
		fds, _ := os.ReadDir(pfile(pid, "fd"))
		for _, f := range fds {
			if to, _ := os.Readlink(pfile(pid, "fd/"+f.Name())); to == screenPath || to == ringPath {
				h.Owner, h.Exclusive = panelSDK, true
				return h
			}
		}
	}
	return h
}
func (n *Node) panelInputs(x object) {
	if time.Now().After(n.owner.until) {
		n.owner = cached{time.Now().Add(time.Minute), done(panelOwner())}
	}
	x["hardware"] = n.owner.result.Data
	if w := readWeather(optDir+weatherName, time.Now()); w != nil {
		x["weather"] = w
	}
	var last *voiceMark
	tailBridge(16<<10, func(b []byte) {
		if m, ok := voiceLine(b); ok {
			last = &voiceMark{m.Time, m.TTS}
		}
	})
	if last != nil {
		x["last_voice"] = last
	}
	if d, e := n.store.read("policy"); e == nil {
		var p struct {
			Model string `json:"primary_model"`
		}
		if json.Unmarshal(d.Full, &p) == nil && modelRx.MatchString(p.Model) {
			x["model"] = p.Model
		}
	}
}
