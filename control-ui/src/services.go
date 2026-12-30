package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"jarviscontrol/rule"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

var routerSocket = jarDir + "/jarvis-control.sock"
var unixClient = &http.Client{Transport: &http.Transport{Proxy: nil, MaxIdleConns: 1, IdleConnTimeout: 8 * time.Second, DisableCompression: true, DialContext: func(c context.Context, _, _ string) (net.Conn, error) {
	var d net.Dialer
	return d.DialContext(c, "unix", routerSocket)
}}, Timeout: 4 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

type Private struct {
	OK         bool   `json:"ok"`
	Configured bool   `json:"configured"`
	TTL        int64  `json:"ttl"`
	Refresh    int64  `json:"refresh"`
	Refreshing bool   `json:"refreshing"`
	Hint       int    `json:"hint"`
	Remaining  int    `json:"remaining"`
	Openings   int    `json:"openings"`
	Jokes      int    `json:"jokes"`
	Address    string `json:"address"`
	Language   string `json:"language"`
	Mode       string `json:"mode"`
	Effort     string `json:"effort"`
	Direct     bool   `json:"direct"`
	Fallback   bool   `json:"fallback"`
	Sticky     int    `json:"sticky"`
	PrimaryS   int    `json:"primary_s"`
	BudgetMS   int    `json:"budget_ms"`
	SafeModels bool   `json:"safe_models"`
	PanelExt   bool   `json:"panel_ext"`
	AudioExt   bool   `json:"audio_ext"`
	Night      bool   `json:"night"`
}

func init() {
	if blendCommand != "" && spotifyAction(blendCommand) == blend {
		commands["blend"] = blendCommand
	}
}

func socketReady() bool {
	i, e := os.Lstat(routerSocket)
	return e == nil && i.Mode()&os.ModeSocket != 0 && owned(i) && i.Mode().Perm() == 0600
}
func private(op string, b []byte) (Private, error) {
	var data Private
	meth := "POST"
	switch op {
	case "meta":
		meth = "GET"
	case "reload", "refresh", "state":
	default:
		return data, errLimits
	}
	if !socketReady() {
		return data, errPerm
	}
	req, _ := http.NewRequest(meth, "http://control.internal/"+op, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	res, e := unixClient.Do(req)
	if e != nil {
		return data, e
	}
	defer res.Body.Close()
	if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 4096)).Decode(&data) != nil || !data.OK {
		return Private{}, errConflict
	}
	switch data.Address {
	case "", "сэр", "шеф", "хозяин", "босс":
	default:
		return Private{}, errInvalid
	}
	if !validLanguage(data.Language) || !knownEffort(data.Effort) || (data.Mode != "normal" && data.Mode != "guest" && data.Mode != "night") {
		return Private{}, errInvalid
	}
	return data, nil
}

type Live struct {
	Status     string  `json:"status"`
	Revision   string  `json:"routing_revision"`
	Rules      int     `json:"routing_rules"`
	Classifier *bool   `json:"routing_classifier_enabled"`
	Logs       *bool   `json:"conversation_log_enabled"`
	External   *bool   `json:"external_tts_enabled"`
	Replace    *bool   `json:"replace_yandex_tts"`
	Hup        *uint64 `json:"completed_hup"`
	Default    string  `json:"routing_default_route"`
}

func timed(port int, path string, v any) (int, int) {
	t := time.Now()
	c := get(port, path, v)
	return c, int(time.Since(t).Milliseconds())
}
func get(port int, path string, v any) int {
	c, e := localClient.Get(fmt.Sprintf("http://127.0.0.1:%d%s", port, path))
	if e != nil {
		return 0
	}
	defer c.Body.Close()
	if v != nil && json.NewDecoder(io.LimitReader(c.Body, 256<<10)).Decode(v) != nil {
		return 0
	}
	if v == nil {
		_, _ = io.Copy(io.Discard, io.LimitReader(c.Body, 2048))
	}
	return c.StatusCode
}
func live() (Live, bool) {
	var a Live
	ok := get(8443, "/healthz", &a) == 200 && a.Status == "ok" && a.Classifier != nil && !*a.Classifier && a.Logs != nil && !*a.Logs && a.Hup != nil && a.Rules == 12 && a.External != nil && a.Replace != nil && len(a.Revision) == 16 && strings.Trim(a.Revision, "0123456789abcdef") == "" && (a.Default == "llm" || a.Default == "yandex")
	if !ok {
		return Live{}, false
	}
	return a, ok
}
func (s *Store) changeState(why, key string, data []byte) error {
	var v Language
	p, e := project("language", data)
	if e != nil || json.Unmarshal(p, &v) != nil {
		return errInvalid
	}
	body := object{"expected": key, "operation": "language", "language": v.Profanity}
	if why == "restore" {
		body["operation"] = "recover"
		body["memory"] = json.RawMessage(data)
	} else if why == "reset" {
		body["operation"] = "clear"
	}
	a, e := private("state", packed(body))
	if e != nil || a.Language != v.Profanity || a.Openings != v.Openings || a.Jokes != v.Jokes {
		return errConflict
	}
	return nil
}
func (s *Store) applyFile(k string, before, full []byte) error {
	switch k {
	case "rules", "external":
		return s.hup(full)
	case "voice":
		return piperRestart(s.dir)
	case "policy":
		var p Policy
		v, e := private("reload", nil)
		if e != nil || json.Unmarshal(full, &p) != nil || v.Sticky != p.Sticky || v.Effort != p.Effort || v.PrimaryS != p.Primary || v.BudgetMS != p.Budget || v.Fallback != p.Fallback || v.Direct != p.Direct {
			return errInvalid
		}
		return nil
	case "persona-core", "persona-primary", "persona-advanced", "options", "display":
		_, e := private("refresh", nil)
		return e
	}
	if k == "audio" {
		return applyAudio()
	}
	if k == "nodes" || k == "studio" || k == "addons" {
		return nil
	}
	return errLimits
}
func hashOK(file string, want ...string) bool {
	got := digestChecked(file)
	return len(got) == 64 && slices.Contains(want, got)
}
func bridgeFile() string { return qbDir + "/quasar-bridge" }
func routerFile() string { return jarDir + "/jarvis-router" }
func refused(title, path string, sums ...string) error {
	switch {
	case digestChecked(path) == "":
		return errPerm
	case !hashOK(path, sums...):
		return userError(title + " другой сборки. Действие отменено, обновите агента Станции")
	}
	return userError(title + " не запущен или не перезапущен после замены. Действие отменено")
}
func bridgeProcess() (procEntry, error) {
	p, ok := running("quasar-bridge", bridgeFile(), qbHash, previousBridge)
	if !ok {
		return p, refused("Мост", bridgeFile(), qbHash, previousBridge)
	}
	return p, nil
}
func routerProcess() (procEntry, error) {
	p, ok := running("jarvis-router", routerFile(), approvedRouter, previousRouter)
	if !ok {
		return p, refused("Роутер", routerFile(), approvedRouter, previousRouter)
	}
	return p, nil
}
func (s *Store) validateEdit(data []byte) error {
	if _, e := bridgeProcess(); e != nil {
		return e
	}
	return s.validateLive(data)
}
func (s *Store) validateLive(data []byte) error {
	if _, e := bridgeDoc(data); e != nil {
		return e
	}
	if !privateDir(qbDir) {
		return errPerm
	}
	if !hashOK(bridgeFile(), qbHash, previousBridge) {
		return refused("Мост", bridgeFile(), qbHash, previousBridge)
	}
	tmp := s.dir + "/.check-" + nonce()[:16] + ".json"
	if e := atomicFile(tmp, data); e != nil {
		return e
	}
	defer os.Remove(tmp)
	ctx, stop := context.WithTimeout(context.Background(), 6*time.Second)
	defer stop()
	c := exec.CommandContext(ctx, bridgeFile(), "-config", tmp, "-check-config")
	c.Dir = "/data/quasar-bridge"
	c.Env = envStation()
	if c.Run() != nil {
		return userError("Встроенный валидатор моста отклонил профиль")
	}
	return nil
}
func until(d time.Duration, f func() bool) bool {
	end := time.Now().Add(d)
	for {
		if f() {
			return true
		}
		if !time.Now().Before(end) {
			return false
		}
		time.Sleep(160 * time.Millisecond)
	}
}
func envStation() []string {
	return []string{"LANG=C", "PATH=/system/bin:/vendor/bin:/system/xbin", "ANDROID_DATA=/data", "ANDROID_ROOT=/system", "ANDROID_ASSETS=/system/app", "ANDROID_STORAGE=/storage", "QUASAR_LLM_STREAM=1"}
}
func running(name, path string, sums ...string) (procEntry, bool) {
	p := oneProcess(name)
	if p.pid <= 1 || !sameExe(p, path) || !hashOK(path, sums...) {
		return p, false
	}
	var a syscall.Stat_t
	var b syscall.Stat_t
	if syscall.Stat(path, &a) != nil || syscall.Stat(fmt.Sprintf("/proc/%d/exe", p.pid), &b) != nil || a.Dev != b.Dev || a.Ino != b.Ino || a.Nlink != 1 || a.Uid != 0 || a.Mode&0022 != 0 {
		return p, false
	}
	return p, true
}
func signalChecked(p procEntry, path string, s syscall.Signal) error {
	if p.pid <= 1 || !sameExe(p, path) || procInfo(p.pid).start != p.start {
		return errConflict
	}
	return syscall.Kill(p.pid, s)
}
func (s *Store) hup(data []byte) error {
	b, e := bridgeDoc(data)
	if e != nil {
		return e
	}
	p, e := rule.CompileRouting(b.Routing)
	if e != nil {
		return errInvalid
	}
	proc, e := bridgeProcess()
	if e != nil {
		return e
	}
	if !bytes.Contains(cmdline(proc.pid), []byte(qbDir+"/config.test.json\x00")) {
		return errConflict
	}
	v, ok := live()
	if !ok {
		return errConflict
	}
	if signalChecked(proc, bridgeFile(), syscall.SIGHUP) != nil {
		return errConflict
	}
	if !until(6*time.Second, func() bool {
		u, ok := live()
		return ok && procInfo(proc.pid).start == proc.start && u.Revision == p.Revision() && *u.Hup > *v.Hup && *u.External == b.External.Enabled && *u.Replace == (b.External.Enabled && b.External.Replace)
	}) {
		return errConflict
	}
	return nil
}
func (s *Store) reloadNow() error {
	d, e := s.read("rules")
	if e != nil {
		return e
	}
	if e = s.validator(d.Full); e != nil {
		return e
	}
	if _, e = s.backup("rules", "reload", d.Full); e != nil {
		return e
	}
	return s.hup(d.Full)
}

// Leave restart ownership to the verified local watcher. Never race a second process.
func (s *Store) restartRouter() error {
	p, e := routerProcess()
	if e != nil {
		return e
	}
	if !goodDir(jarDir) {
		return errPerm
	}
	if !watchOK() {
		return userError("Наблюдатель роутера не найден. Перезапуск отменён")
	}
	d, e := s.read("policy")
	if e != nil {
		return e
	}
	if _, e = s.backup("policy", "restart", d.Full); e != nil {
		return e
	}
	if signalChecked(p, routerFile(), syscall.SIGTERM) != nil {
		return errConflict
	}
	if !until(38*time.Second, func() bool {
		q := oneProcess("jarvis-router")
		if q.pid == p.pid || q.pid < 2 || !sameExe(q, routerFile()) || get(8090, "/healthz", nil) != 200 {
			return false
		}
		a, e := private("meta", nil)
		return e == nil && a.SafeModels
	}) {
		return userError("Нет подтверждения перезапуска роутера")
	}
	return nil
}
func onlyPiper() bool {
	found, e := filepath.Glob(home + "/.jarvis-piper*/control.py")
	return e == nil && len(found) == 1 && found[0] == piperDir+"/control.py"
}
func piperRestart(dir string) error {
	if !onlyPiper() {
		return userError("Каталог Piper не найден, не тот или их несколько. Перезапуск отменён")
	}
	if !privateDir(piperDir) || !privateDir(home+"/.ssh") || !hashOK(dir+"/../piper-reload.py", reloadPyHash) {
		return errPerm
	}
	ctx, cancel := context.WithTimeout(context.Background(), 29*time.Second)
	defer cancel()
	c := exec.CommandContext(ctx, prefix+"/bin/python3", "-I", "-B", dir+"/../piper-reload.py")
	c.Env = envHub()
	c.Dir = home
	if c.Run() != nil || get(18095, "/healthz", nil) != 200 {
		return userError("Piper не подтвердил готовность. Проверьте запас памяти и состояние HA")
	}
	return nil
}
func (n *Node) restartPiper() error {
	s := n.store
	d, e := s.read("voice")
	if e != nil {
		return e
	}
	if _, e = s.backup("voice", "restart", d.Full); e != nil {
		return e
	}
	return piperRestart(s.dir)
}

// Optional local alias. The router owns the playlist ID.
var blendCommand string

var commands = map[string]string{"pause": "пауза", "next": "переключи трек", "prev": "предыдущий трек", "dj": "включи ди-джея", "liked": "включи любимые треки", "day": "дневной плейлист", "blend": "включи синтез"}

func (n *Node) spotify(q Request) Reply {
	text, ok := commands[q.Item]
	if !ok || spotifyAction(text) == 0 {
		return outcome(errLimits)
	}
	if _, e := routerProcess(); e != nil {
		return outcome(e)
	}
	data := packed(object{"messages": []object{{"role": "system", "content": "JARVIS_LOCAL_EXEC"}, {"role": "user", "content": text}}, "stream": false})
	c := &http.Client{Timeout: 9 * time.Second, Transport: localClient.Transport, CheckRedirect: localClient.CheckRedirect}
	res, e := c.Post("http://127.0.0.1:8090/v1/chat/completions", "application/json", bytes.NewReader(data))
	if e != nil {
		return fail("Нет подтверждения от Spotify")
	}
	defer res.Body.Close()
	var v struct {
		Choices []struct{ Message struct{ Content string } }
	}
	if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 4000)).Decode(&v) != nil || len(v.Choices) != 1 {
		return fail("Локальный обработчик отклонил команду")
	}
	line := v.Choices[0].Message.Content
	if q.Item == "blend" && line == "Плейлист «Синтез» в Spotify не настроен." {
		return fail(line)
	}
	if !strings.HasPrefix(line, "Отправил") && !strings.HasPrefix(line, "Открываю") && !strings.HasSuffix(line, "трек.") {
		return fail("Сессия Spotify недоступна или неоднозначна")
	}
	if q.Item == "pause" && !until(3*time.Second, func() bool { return mediaState() == 2 }) {
		return fail("Команда отправлена, пауза не подтверждена")
	}
	return done(object{"sent": true})
}
func validWAV(b []byte) bool {
	if len(b) <= 44 || len(b) > 44+22050*2*36 || len(b)%2 != 0 {
		return false
	}
	u := func(n int) int { return int(binary.LittleEndian.Uint32(b[n : n+4])) }
	return string(b[:4]) == "RIFF" && u(4) == len(b)-8 && string(b[8:16]) == "WAVEfmt " && u(16) == 16 && u(20) == 65537 && u(24) == 22050 && u(28) == 44100 && u(32) == 1048578 && string(b[36:40]) == "data" && u(40) == len(b)-44
}
func (n *Node) speak(q Request) Reply {
	var x struct {
		Text string `json:"text"`
	}
	if !strict(q.Data, &x) || len([]rune(x.Text)) > 82 || len(strings.TrimSpace(x.Text)) < 1 || !safeText(x.Text) || strings.ContainsAny(x.Text, "\r\n<>[]") {
		return outcome(errInvalid)
	}
	if q.Op == "speaker" && (len([]rune(x.Text)) > 40 || !hashOK(n.dir+"/VoiceCheck.jar", packagedPlayer) || mediaState() != 2) {
		return fail("Для теста нужны до 40 знаков, встроенный динамик и пауза Spotify")
	}
	// The existing credential stays inside this helper and is read only for an explicit test.
	b, e := safeRead("/data/local/jarvis-tts/puriso.token", 128, 0600)
	if e != nil {
		return outcome(errPerm)
	}
	defer clear(b)
	key := strings.TrimSpace(string(b))
	if len(key) != 64 || strings.Trim(key, "0123456789abcdefABCDEF") != "" {
		return outcome(errPerm)
	}
	c := &http.Client{Transport: localClient.Transport, Timeout: 6 * time.Second, CheckRedirect: localClient.CheckRedirect}
	req, _ := http.NewRequest("POST", "http://127.0.0.1:18095/v1/tts", bytes.NewReader(packed(x)))
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	res, e := c.Do(req)
	if e != nil {
		return fail("Нет ответа от синтезатора")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return fail("Piper вернул HTTP " + strconv.Itoa(res.StatusCode))
	}
	wav, e := readLimit(res.Body, 44+44100*36)
	if e != nil || !validWAV(wav) || res.Header.Get("Content-Type") != "audio/wav" || int64(len(wav)) != res.ContentLength {
		return fail("Звук не прошёл проверку")
	}
	if q.Op == "wav" {
		return Reply{OK: true, Audio: wav}
	}
	if len(wav) > 44+44100*7 {
		return fail("Проба на колонке ограничена семью секундами")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	p := exec.CommandContext(ctx, "/system/bin/app_process", "/system/bin", "local.puriso.VoiceCheck")
	p.Stdin = bytes.NewReader(wav)
	p.Env = append(envStation(), "CLASSPATH="+n.dir+"/VoiceCheck.jar")
	if p.Run() != nil {
		return fail("Проба не состоялась. Проверьте HDMI, паузу, mute и громкость до 55")
	}
	return done(object{"played": true})
}

func liveTimed() (Live, int, bool) {
	t := time.Now()
	a, ok := live()
	return a, int(time.Since(t).Milliseconds()), ok
}
