package options

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func sample(t testing.TB) (Config, []byte) {
	t.Helper()
	b, e := os.ReadFile("testdata/v1.json")
	if e != nil {
		t.Fatal(e)
	}
	c, e := Parse(b, Green)
	if e != nil {
		t.Fatal(e)
	}
	return c, b
}
func encode(t testing.TB, c Config) []byte {
	t.Helper()
	b, e := json.Marshal(c)
	if e != nil {
		t.Fatal(e)
	}
	return b
}
func protected(t testing.TB) string {
	t.Helper()
	d := t.TempDir()
	if e := os.Chmod(d, 0700); e != nil {
		t.Fatal(e)
	}
	return d
}
func TestStrictStructure(t *testing.T) {
	c, b := sample(t)
	if c.Guest.Enabled || !c.Preview.Enabled || c.Macros.Enabled || !c.Status.Enabled {
		t.Fatal("defaults")
	}
	cases := [][]byte{
		nil, []byte("{}"), []byte("null"), append([]byte{0xff}, b...), bytes.Repeat([]byte{' '}, MaxBytes+1), append(b, '1'),
	}
	s := string(encode(t, c))
	for _, pair := range [][2]string{
		{`"version":1`, `"version":2`}, {`"version":1`, `"Version":1`}, {`"version":1`, `"version":1,"version":1`},
		{`"version":1`, `"version":1,"versio\u006e":1`}, {`"guest":{"enabled":false}`, `"guest":{"enabled":false,"enabled":true}`},
		{`"enabled":false`, `"enabled":null`}, {`"enabled":true`, `"enabled":0`}, {`"enabled":true`, `"enabled":"true"`},
		{`"enabled":true`, `"enabled":true,"regex":"(.*"`}, {`"version":1`, `"version":1,"path":"/tmp/x"`},
		{`"enabled":true`, `"enabled":true,"file":"../x"`}, {`"guest":{"enabled":false}`, `"guest":{}`}, {`"status":{"enabled":true},`, ""},
		{`"words":[`, `"words":null,"other":[`}, {`"start":"23:00"`, `"start":"\ud800"`},
	} {
		r := strings.Replace(s, pair[0], pair[1], 1)
		if r == s {
			t.Fatal("invalid fixture")
		}
		cases = append(cases, []byte(r))
	}
	for i, b := range cases {
		if _, e := Parse(b, All); e == nil {
			t.Errorf("accepted case %d", i)
		}
	}
	t.Logf("invalid_structures_rejected=%d", len(cases))
}
func TestLimitsAndOptIn(t *testing.T) {
	_, b := sample(t)
	for i, bad := range []func(*Config){
		func(c *Config) { c.Night.Volume = 100 }, func(c *Config) { c.Night.Volume = -1 }, func(c *Config) { c.Night.Start = "24:00" },
		func(c *Config) { c.Night.End = "7:55" }, func(c *Config) { c.Night.End = c.Night.Start }, func(c *Config) { c.Night.Brightness = 36 },
		func(c *Config) { c.Preview.Ring = "#fffffg" }, func(c *Config) { c.Preview.Brightness = 101 }, func(c *Config) { c.Preview.Clock = "transparent" },
		func(c *Config) { c.Speech.Style = "shell" }, func(c *Config) { c.Pronunciation.Words[1].From = "SpOTify" },
		func(c *Config) { c.Pronunciation.Words[0].To = "Джарвис" }, func(c *Config) { c.Pronunciation.Words[0].From = "(a.*" },
		func(c *Config) { c.Pronunciation.Words[0].To = "../hi" }, func(c *Config) { c.Pronunciation.Words[0].To = "<speak>" },
		func(c *Config) { c.Pronunciation.Words = make([]Word, 33) }, func(c *Config) { c.Macros.Items[0].Phrase = "стоп" },
		func(c *Config) { c.Macros.Items[0].Phrase = "который сейчас час" }, func(c *Config) { c.Macros.Items[0].Reply = "запусти команду" },
		func(c *Config) { c.Macros.Items = append(c.Macros.Items, c.Macros.Items...) }, func(c *Config) { c.Macros.Items[0].Phrase = "подумай" },
	} {
		c, _ := Parse(b, All)
		bad(&c)
		if _, e := Parse(encode(t, c), All); e == nil {
			t.Errorf("accepted parameter %d", i)
		}
	}
	c, _ := Parse(b, Green)
	c.Guest.Enabled = true
	c.Speech.Enabled = true
	if c.Validate(Green) == nil || c.Validate(GuestSpeech) != nil {
		t.Fatal("scope")
	}
	c.Macros.Enabled = true
	if c.Validate(GuestSpeech) == nil || c.Validate(All) != nil {
		t.Fatal("scope expansion")
	}
}
func TestNightClock(t *testing.T) {
	c, _ := sample(t)
	at := func(h, m int) time.Time { return time.Date(2026, 12, 22, h, m, 0, 0, moscow).UTC() }
	if c.Night.Active(at(23, 1)) {
		t.Fatal("disabled")
	}
	c.Night.Enabled = true
	for _, p := range []struct {
		h, m int
		want bool
	}{{22, 59, false}, {23, 0, true}, {0, 0, true}, {6, 59, true}, {7, 0, false}, {12, 5, false}} {
		if c.Night.Active(at(p.h, p.m)) != p.want {
			t.Error("wrong midnight boundary")
		}
	}
	c.Night.Start = "07:00"
	c.Night.End = "12:00"
	if !c.Night.Active(at(7, 0)) || c.Night.Active(at(12, 0)) || c.Night.Active(at(0, 0)) {
		t.Fatal("day interval")
	}
}
func TestDictionaryAndCommands(t *testing.T) {
	c, _ := sample(t)
	if _, ok := c.Local("проверка связи"); ok || c.Speak("Spotify") != "Spotify" {
		t.Fatal("disabled")
	}
	c.Pronunciation.Enabled = true
	c.Macros.Enabled = true
	for in, want := range map[string]string{
		"Это SPOTIFY, Piper.":             "Это Спотифай, Пайпер.",
		"spotify2 7Piper Пайпер и Piper!": "spotify2 7Piper Пайпер и Пайпер!",
		"яSpotify и Spotify_про":          "яSpotify и Spotify_про",
		"Блядь, 3,14!":                    "Блядь, 3,14!",
	} {
		if c.Speak(in) != want {
			t.Error("boundary")
		}
	}
	c.Pronunciation.Words = []Word{{"Раз", "Два"}, {"Два", "Три"}}
	if c.Speak("Раз") != "Два" {
		t.Error("recursive")
	}
	c.Pronunciation.Words = []Word{{"а", "развёрнуто"}}
	x := strings.Repeat("а ", 200)
	if c.Speak(x) != x {
		t.Error("expansion limit")
	}
	for _, p := range []string{"ты на связи", "поприветствуй гостей", "не проверка связи", "что значит проверка связи", "который сейчас час", "проверка связи стоп", "подумай, проверка связи", "громче", "дальше"} {
		if _, ok := c.Local(p); ok {
			t.Error("false positive")
		}
	}
	if _, ok := c.Local("Джарвис, ПРОВЕРКА  связи!"); !ok {
		t.Fatal("expected")
	}
	c.Macros.Items[0].Enabled = false
	if _, ok := c.Local("проверка связи"); ok {
		t.Fatal("disabled item")
	}
	c.Greeting.Enabled = true
	if _, ok := c.Local("поприветствуй гостей"); !ok {
		t.Fatal("greeting")
	}
}
func TestStorageAndReload(t *testing.T) {
	dir := protected(t)
	path := filepath.Join(dir, Name)
	s := New(dir, All)
	c, b := sample(t)
	if _, e := s.Load(); e == nil {
		t.Fatal("unexpected file")
	}
	if e := Save(dir, b, All); e != nil {
		t.Fatal(e)
	}
	old, e := os.Stat(path)
	if e != nil || old.Mode().Perm() != 0600 {
		t.Fatal("unsafe mode")
	}
	if v, e := s.Load(); e != nil || v.Guest.Enabled {
		t.Fatal("first")
	}
	c.Guest.Enabled = true
	if e := Save(dir, encode(t, c), All); e != nil {
		t.Fatal(e)
	}
	now, e := os.Stat(path)
	if e != nil || os.SameFile(old, now) {
		t.Fatal("in-place write")
	}
	if v, e := s.Load(); e != nil || !v.Guest.Enabled {
		t.Fatal("reload")
	}
	if Save(dir, []byte("{}"), All) == nil {
		t.Error("bad write")
	}
	if got, _ := os.ReadFile(path); !bytes.Equal(got, encode(t, c)) {
		t.Fatal("last valid lost")
	}
	if e := os.WriteFile(path, []byte("{"), 0600); e != nil {
		t.Fatal(e)
	}
	if v, e := s.Load(); e == nil || !v.Guest.Enabled {
		t.Fatal("guest must survive bad write")
	}
	if e := Save(dir, b, All); e != nil {
		t.Fatal(e)
	}
	if v, e := s.Load(); e != nil || v.Guest.Enabled {
		t.Fatal("recovery")
	}
	fd, e := os.ReadDir(dir)
	if e != nil || len(fd) != 1 || fd[0].Name() != Name {
		t.Error("stale temp")
	}
}
func TestUnsafeFiles(t *testing.T) {
	_, b := sample(t)
	for _, kind := range []string{"file_mode", "dir_mode", "symlink", "hardlink", "dirlink"} {
		t.Run(kind, func(t *testing.T) {
			dir := protected(t)
			path := filepath.Join(dir, Name)
			outside := filepath.Join(protected(t), "outside")
			check := func(e error) {
				if e != nil {
					t.Fatal(e)
				}
			}
			check(os.WriteFile(outside, b, 0600))
			switch kind {
			case "file_mode":
				check(os.WriteFile(path, b, 0644))
				check(os.Chmod(path, 0644))
			case "dir_mode":
				check(os.Chmod(dir, 0755))
			case "symlink":
				check(os.Symlink(outside, path))
			case "hardlink":
				check(os.Link(outside, path))
			case "dirlink":
				alias := filepath.Join(protected(t), "alias")
				check(os.Symlink(dir, alias))
				dir = alias
			}
			if Save(dir, b, All) == nil {
				t.Error("unsafe destination")
			}
			if _, e := New(dir, All).Load(); e == nil {
				t.Error("unsafe source")
			}
			if got, _ := os.ReadFile(outside); !bytes.Equal(got, b) {
				t.Error("outside file changed")
			}
		})
	}
}
func TestSnapshotRace(t *testing.T) {
	dir := protected(t)
	c, b := sample(t)
	c.Guest.Enabled = true
	c.Speech.Enabled = true
	alt := encode(t, c)
	if e := Save(dir, b, All); e != nil {
		t.Fatal(e)
	}
	s := New(dir, All)
	if _, e := s.Load(); e != nil {
		t.Fatal(e)
	}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 90; j++ {
				x, _ := s.Load()
				if x.Version != 1 || x.Guest.Enabled != x.Speech.Enabled {
					t.Error("partial state")
					return
				}
			}
		}()
	}
	for k := 0; k < 40; k++ {
		if e := Save(dir, [][]byte{b, alt}[k%2], All); e != nil {
			t.Fatal(e)
		}
	}
	wg.Wait()
}
func BenchmarkOptionLoad(b *testing.B) {
	dir := protected(b)
	_, raw := sample(b)
	if e := Save(dir, raw, All); e != nil {
		b.Fatal(e)
	}
	s := New(dir, All)
	if _, e := s.Load(); e != nil {
		b.Fatal(e)
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, e := s.Load(); e != nil {
			b.Fatal(e)
		}
	}
}
func BenchmarkMaxDictionary(b *testing.B) {
	c, _ := sample(b)
	c.Pronunciation.Enabled = true
	for i := 0; i < 30; i++ {
		c.Pronunciation.Words = append(c.Pronunciation.Words, Word{From: fmt.Sprintf("Запись%c", 'а'+i), To: "слово"})
	}
	if e := c.Validate(All); e != nil {
		b.Fatal(e)
	}
	q := strings.Repeat("Сервер работает, Spotify. ", 20)
	b.ReportAllocs()
	for b.Loop() {
		c.Speak(q)
	}
}
