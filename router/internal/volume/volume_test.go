package volume

import (
	"context"
	"encoding/binary"
	"errors"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

type fake struct {
	mu    sync.Mutex
	index int
	sets  []int
	at    []time.Time
	stuck bool
	ready error
	slow  time.Duration
}

func (f *fake) Ready(context.Context) error { return f.ready }
func (f *fake) Get(context.Context) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.index, nil
}
func (f *fake) Set(_ context.Context, i int) error {
	time.Sleep(f.slow)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sets, f.at = append(f.sets, i), append(f.at, time.Now())
	if !f.stuck {
		f.index = i
	}
	return nil
}
func (f *fake) turn(i int) { f.mu.Lock(); f.index = i; f.mu.Unlock() }
func (f *fake) now() int   { v, _ := f.Get(nil); return v }

func build(t *testing.T, index int, body string) (*Controller, *fake) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "smooth-audio.json")
	if body != "" {
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	f := &fake{index: index}
	return New(path, f), f
}

const on = `{"version":1,"enabled":true,"scale":"station","tens":true,"nudge":5,"ramp_ms":400,"start_ms":500,"pause_ms":300,"track_ms":250,"sleep_s":30,"ceiling":60,"duck":{"enabled":true,"percent":35,"down_ms":200,"up_ms":700}}`

func TestScale(t *testing.T) {
	if Register(50) != 161 || Register(100) != 207 || Register(0) != 0 {
		t.Fatal("register", Register(50), Register(100))
	}
	seen := map[int]bool{}
	for i := 1; i <= Max; i++ {
		seen[Register(i)] = true
		if Index(i, Station) != i || Percent(i, Station) != i {
			t.Fatal("station scale must keep every percent", i)
		}
		if i > 1 && (StationDB(i) < StationDB(i-1) || Index(i, Even) < Index(i-1, Even)) {
			t.Fatal("order", i)
		}
	}
	if len(seen) != 87 {
		t.Fatal("distinct registers", len(seen))
	}
	if Index(0, Even) != 0 || Index(1, Even) != 1 || Index(100, Even) != 100 {
		t.Fatal("even ends")
	}
}

func TestCurve(t *testing.T) {
	if Gain(0) != 0 || Gain(-4) != 0 || math.Abs(Gain(100)-1) > 1e-9 || Gain(140) != Gain(100) {
		t.Fatal("ends")
	}
	for i := 2; i <= Max; i++ {
		jump := 20 * math.Log10(Gain(float64(i))/Gain(float64(i-1)))
		if jump < .5 || jump > .6 {
			t.Fatalf("%d%%: %.3f dB", i, jump)
		}
	}
	if Gain(1) > .0022 || Gain(2)-Gain(1) > .0002 {
		t.Fatal("quiet end", Gain(1), Gain(2))
	}
}

func TestPlan(t *testing.T) {
	for _, tc := range [][3]int{{50, 37, 400}, {0, 100, 1500}, {100, 0, 150}, {10, 1, 500}, {37, 38, 400}, {5, 9, 1000}} {
		length := time.Duration(tc[2]) * time.Millisecond
		steps := Plan(tc[0], tc[1], length, Tick)
		if len(steps) == 0 || steps[len(steps)-1].Index != tc[1] || steps[len(steps)-1].At > length {
			t.Fatal(tc, steps)
		}
		last, at := tc[0], time.Duration(-1)
		for _, s := range steps {
			if s.At <= at || (s.Index-last)*(tc[1]-tc[0]) <= 0 {
				t.Fatal(tc, steps)
			}
			last, at = s.Index, s.At
		}
	}
	if Plan(20, 20, time.Second, Tick) != nil {
		t.Fatal("no work expected")
	}
	if s := Plan(40, 20, 0, Tick); len(s) != 1 || s[0] != (Step{Index: 20}) {
		t.Fatal(s)
	}
	if s := Plan(50, 1, 30*time.Second, Tick); len(s) > 49 {
		t.Fatal("too many writes", len(s))
	}
	if s := Plan(-9, 900, 0, 0); s[len(s)-1].Index != 100 {
		t.Fatal(s)
	}
}

func TestFader(t *testing.T) {
	const rate = 48000
	f := NewFader(rate, 0)
	f.To(100, 200*time.Millisecond)
	pcm := make([]byte, rate/2*4)
	for i := 0; i < len(pcm); i += 2 {
		binary.LittleEndian.PutUint16(pcm[i:], uint16(20000))
	}
	f.S16(pcm, 2)
	prev, jump := 0, 0
	for i := 0; i < len(pcm); i += 4 {
		l, r := int(int16(binary.LittleEndian.Uint16(pcm[i:]))), int(int16(binary.LittleEndian.Uint16(pcm[i+2:])))
		if l != r || l < prev {
			t.Fatal("channels or order")
		}
		jump = max(jump, l-prev)
		prev = l
	}
	if !f.Settled() || prev != 20000 || jump > 20 {
		t.Fatal(f.Settled(), prev, jump)
	}
	f.To(0, 0)
	f.S16(pcm[:8], 2)
	if binary.LittleEndian.Uint64(pcm[:8]) != 0 {
		t.Fatal("silence")
	}
}

func TestConfig(t *testing.T) {
	if _, err := Parse([]byte(on)); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"", "null", "{}", on + "{}", strings.Replace(on, `"ramp_ms":400`, `"ramp_ms":149`, 1), strings.Replace(on, `"ramp_ms":400`, `"ramp_ms":1501`, 1),
		strings.Replace(on, `"percent":35`, `"percent":101`, 1), strings.Replace(on, `"nudge":5`, `"nudge":0`, 1), strings.Replace(on, `station`, `loud`, 1),
		strings.Replace(on, `"version":1`, `"version":2`, 1), strings.Replace(on, `"tens":true`, `"tens":true,"shell":"x"`, 1), strings.Replace(on, `"sleep_s":30`, `"sleep_s":3601`, 1)} {
		if _, err := Parse([]byte(bad)); err == nil {
			t.Fatal("accepted", bad)
		}
	}
	if !Default().valid() || Default().Enabled {
		t.Fatal("default must be valid and off")
	}
}

func TestPhrases(t *testing.T) {
	c := Default()
	rule := regexp.MustCompile(`(?i)` + RulePattern)
	for text, want := range map[string]Command{
		"сделай громкость 37":                           {Kind: Set, Value: 37},
		"Джарвис, громкость на тридцать семь процентов": {Kind: Set, Value: 37},
		"громкость 5":            {Kind: Set, Value: 50},
		"громкость 5 процентов":  {Kind: Set, Value: 5},
		"поставь звук на 8%":     {Kind: Set, Value: 8},
		"Громкость на максимум!": {Kind: Set, Value: 100},
		"потише на 5 процентов":  {Kind: Shift, Value: -5},
		"прибавь на 3 процента":  {Kind: Shift, Value: 3},
		"сделай погромче":        {Kind: Shift, Value: 5},
		"Тише.":                  {Kind: Shift, Value: -5},
		"убавь громкость на двадцать один процент": {Kind: Shift, Value: -21},
		"плавно выключи музыку за 30 секунд":       {Kind: Fade, Length: 30 * time.Second},
		"плавно выключи музыку":                    {Kind: Fade, Length: 30 * time.Second},
		"выключи музыку плавно за двадцать минут":  {Kind: Fade, Length: 20 * time.Minute},
		"выключи музыку за полчаса":                {Kind: Fade, Length: 30 * time.Minute},
		"какая сейчас громкость?":                  {Kind: Ask},
	} {
		if got := Understand(text, c); got != want {
			t.Errorf("%q: %+v", text, got)
		}
		if !rule.MatchString(text) {
			t.Errorf("rule misses %q", text)
		}
	}
	c.Tens = false
	if Understand("громкость 5", c).Value != 5 {
		t.Fatal("tens off")
	}
	c.Tens = true
	for _, text := range []string{"", "какая погода", "поставь таймер на 5 минут", "выключи музыку", "громкость 137", "включи звук дождя", "что такое громкость звука", "добавь музыку", "выключи свет за 5 минут", "громкость 37 и свет", "увеличь", "прибавь на ноль процентов", "плавно выключи музыку за пять попугаев", "выключи музыку за 3 часа"} {
		if got := Understand(text, c); got.Kind != None {
			t.Errorf("%q: %+v", text, got)
		}
	}
	for _, text := range []string{"какая погода", "поставь таймер на 5 минут", "выключи музыку", "включи свет", "расскажи про громкость звука", "сделай громкость 37 и включи свет"} {
		if rule.MatchString(text) {
			t.Errorf("rule steals %q", text)
		}
	}
}

func TestMove(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c, f := build(t, 50, on)
		start := time.Now()
		if got, err := c.To(t.Context(), 37, -1); err != nil || got != 37 {
			t.Fatal(got, err)
		}
		if s := c.Status(t.Context()); !s.Ramping || *s.Target != 37 {
			t.Fatal("ramping status")
		}
		time.Sleep(time.Second)
		synctest.Wait()
		if f.now() != 37 || len(f.sets) < 5 || f.at[len(f.at)-1].Sub(start) != 400*time.Millisecond {
			t.Fatal(f.sets, f.at[len(f.at)-1].Sub(start))
		}
		for i := 1; i < len(f.sets); i++ {
			if f.sets[i-1]-f.sets[i] > 3 {
				t.Fatal("jump", f.sets)
			}
		}
		s := c.Status(t.Context())
		if s.Ramping || *s.Index != 37 || *s.Percent != 37 || *s.Register != Register(37) || s.Error != "" {
			t.Fatalf("%+v", s)
		}
		f.turn(60)
		if s = c.Status(t.Context()); s.Target != nil || *s.Percent != 60 {
			t.Fatal("knob must win", s)
		}
	})
}

func TestCeiling(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		for _, scale := range []string{Station, Even} {
			c, f := build(t, 20, strings.Replace(on, `"scale":"station"`, `"scale":"`+scale+`"`, 1))
			for _, move := range []func(){
				func() { _, _ = c.To(t.Context(), 100, 0) },
				func() { _, _ = c.By(t.Context(), 100) },
				func() { _, _ = c.Voice(t.Context(), "громкость на максимум", nil) },
			} {
				move()
				time.Sleep(2 * time.Second)
				synctest.Wait()
				if f.now() != 60 {
					t.Fatal("ceiling", scale, f.now())
				}
			}
			for _, v := range f.sets {
				if v > 60 {
					t.Fatal("above the ceiling", v)
				}
			}
			if s := c.Status(t.Context()); s.Ceiling != 60 {
				t.Fatal(s.Ceiling)
			}
		}
		c, f := build(t, 80, on)
		if got, err := c.By(t.Context(), 5); err != nil || got != 80 {
			t.Fatal("a louder manual level is kept, not raised", got, err)
		}
		if text, _ := c.Voice(t.Context(), "громкость на максимум", nil); !strings.Contains(text, "потолок") {
			t.Fatal(text)
		}
		_, _ = c.To(t.Context(), 70, 0)
		time.Sleep(2 * time.Second)
		synctest.Wait()
		if f.now() != 70 {
			t.Fatal("going down is always allowed", f.now())
		}
	})
}

func TestSlowWritesStaySmooth(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c, f := build(t, 10, on)
		f.slow = 90 * time.Millisecond
		_, _ = c.To(t.Context(), 60, 0)
		time.Sleep(5 * time.Second)
		synctest.Wait()
		if f.now() != 60 {
			t.Fatal(f.now())
		}
		for i := 1; i < len(f.sets); i++ {
			if gap := f.at[i].Sub(f.at[i-1]); gap < Tick {
				t.Fatal("caught up with a burst", gap)
			}
		}
	})
}

func TestRise(t *testing.T) {
	for from := 0; from <= Max; from++ {
		for to := from + 1; to <= Max; to++ {
			last, at := from, time.Duration(0)
			for _, s := range Plan(from, to, 0, Tick) {
				if gap := StationDB(s.Index) - StationDB(max(last, 1)); gap > 3.3 {
					t.Fatal("leap", from, to, last, s.Index, gap)
				}
				last, at = s.Index, s.At
			}
			total := StationDB(to) - StationDB(max(from, 1))
			if last != to || at.Seconds() > 1.5 || total > 4 && total/at.Seconds() > Rise+3 {
				t.Fatal("rise", from, to, last, at, total)
			}
		}
	}
	if p := Plan(100, 0, 0, Tick); len(p) != 1 || p[0].Index != 0 {
		t.Fatal("down stays immediate", p)
	}
}

func TestRapidShifts(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c, f := build(t, 40, on)
		for range 5 {
			if _, err := c.By(t.Context(), 1); err != nil {
				t.Fatal(err)
			}
			time.Sleep(50 * time.Millisecond)
		}
		time.Sleep(time.Second)
		synctest.Wait()
		if f.now() != 45 {
			t.Fatal("five single steps", f.now())
		}
	})
}

func TestKnobStopsRamp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c, f := build(t, 80, on)
		stopped := false
		if err := c.FadeOut(t.Context(), 30*time.Second, func(context.Context) error { stopped = true; return nil }); err != nil {
			t.Fatal(err)
		}
		time.Sleep(10 * time.Second)
		synctest.Wait()
		f.turn(90)
		time.Sleep(40 * time.Second)
		synctest.Wait()
		if stopped || f.now() != 90 || c.Status(t.Context()).Error != ErrMoved.Error() {
			t.Fatal("manual change must cancel the fade", f.now())
		}
	})
}

func TestFadeOutRestores(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c, f := build(t, 60, on)
		start, at, level := time.Now(), time.Duration(0), 0
		text, ok := c.Voice(t.Context(), "плавно выключи музыку за 30 секунд", func(context.Context) error {
			at, level = time.Since(start), f.now()
			return nil
		})
		if !ok || text != "Плавно выключаю музыку за 30 секунд." {
			t.Fatal(text)
		}
		time.Sleep(time.Minute)
		synctest.Wait()
		if at < 29*time.Second || at > 30*time.Second || level != 1 || f.now() != 60 {
			t.Fatal(at, level, f.now())
		}
		if len(f.sets) > 90 {
			t.Fatal("writes", len(f.sets))
		}
	})
}

func TestCommandDuringFade(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c, f := build(t, 50, on)
		_ = c.FadeOut(t.Context(), time.Minute, func(context.Context) error { t.Error("must not pause"); return nil })
		time.Sleep(50 * time.Second)
		if _, err := c.By(t.Context(), 5); err != nil {
			t.Fatal(err)
		}
		time.Sleep(2 * time.Minute)
		synctest.Wait()
		if f.now() != 55 {
			t.Fatal("shift counts from the level before the fade", f.now())
		}
		_ = c.FadeOut(t.Context(), time.Minute, func(context.Context) error { t.Error("must not pause"); return nil })
		time.Sleep(50 * time.Second)
		c.Stop()
		synctest.Wait()
		if f.now() != 55 {
			t.Fatal("stop returns the level", f.now())
		}
	})
}

func TestDuck(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c, f := build(t, 60, on)
		restore, err := c.Duck(t.Context(), 35)
		if err != nil {
			t.Fatal(err)
		}
		time.Sleep(200 * time.Millisecond)
		synctest.Wait()
		if f.now() != 21 {
			t.Fatal("duck", f.now())
		}
		if err = restore(t.Context()); err != nil {
			t.Fatal(err)
		}
		time.Sleep(700 * time.Millisecond)
		synctest.Wait()
		if f.now() != 60 {
			t.Fatal("restore", f.now())
		}
		restore, _ = c.Duck(t.Context(), 35)
		time.Sleep(time.Second)
		synctest.Wait()
		f.turn(44)
		_ = restore(t.Context())
		time.Sleep(time.Second)
		synctest.Wait()
		if f.now() != 44 {
			t.Fatal("manual level lost", f.now())
		}
		restore, _ = c.Duck(t.Context(), 35)
		_, _ = c.To(t.Context(), 30, -1)
		_ = restore(t.Context())
		time.Sleep(time.Second)
		synctest.Wait()
		if f.now() != 30 {
			t.Fatal("explicit level lost", f.now())
		}
	})
}

func TestAround(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c, f := build(t, 50, on)
		start := time.Now()
		if c.Around(t.Context(), Pausing, func() string {
			if f.now() != 1 || time.Since(start) != 300*time.Millisecond {
				t.Error("pause must come after the ramp", f.now(), time.Since(start))
			}
			return "ok"
		}) != "ok" {
			t.Fatal("text")
		}
		time.Sleep(200 * time.Millisecond)
		synctest.Wait()
		if f.now() != 1 {
			t.Fatal("too early")
		}
		time.Sleep(time.Second)
		synctest.Wait()
		if f.now() != 50 {
			t.Fatal("restore", f.now())
		}
	})
}

func TestRefusals(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c, f := build(t, 50, strings.Replace(on, `"enabled":true,"scale"`, `"enabled":false,"scale"`, 1))
		if _, err := c.To(t.Context(), 10, 0); !errors.Is(err, ErrOff) {
			t.Fatal(err)
		}
		if text, ok := c.Voice(t.Context(), "громкость 37", nil); !ok || !strings.Contains(text, "выключена") {
			t.Fatal(text)
		}
		c, f = build(t, 50, "")
		if _, ok := c.Voice(t.Context(), "громкость 37", nil); ok || c.Present() {
			t.Fatal("no file, no feature")
		}
		c, f = build(t, 50, "{broken")
		if _, ok := c.Voice(t.Context(), "громкость 37", nil); ok || c.Status(t.Context()).Error == "" {
			t.Fatal("broken file must be visible and off")
		}
		c, f = build(t, 50, on)
		f.ready = ErrFirmware
		if _, err := c.To(t.Context(), 10, 0); !errors.Is(err, ErrFirmware) || len(f.sets) != 0 {
			t.Fatal("unknown firmware must not be written", err)
		}
		c, f = build(t, 50, on)
		f.stuck = true
		_, _ = c.To(t.Context(), 40, 0)
		time.Sleep(time.Second)
		synctest.Wait()
		if c.Status(t.Context()).Error != ErrRefused.Error() {
			t.Fatal("silent refusal")
		}
	})
	var none *Controller
	if none.Enabled() || none.Present() || none.Around(t.Context(), Pausing, func() string { return "x" }) != "x" {
		t.Fatal("nil controller")
	}
	none.Stop()
	none.Reload()
}

func TestBinder(t *testing.T) {
	var calls []string
	reply := map[string]string{binderGet: "Result: Parcel(00000000 00000025 '....%...')\n", binderMax: "Result: Parcel(00000000 00000064 '....d...')\n", binderMin: "Result: Parcel(00000000 00000000 '........')\n", binderSet: "Result: Parcel(00000000    '....')\n"}
	b := &Binder{run: func(_ context.Context, args ...string) (string, error) {
		calls = append(calls, strings.Join(args, " "))
		return reply[args[0]], nil
	}}
	if v, err := b.Get(t.Context()); err != nil || v != 37 {
		t.Fatal(v, err)
	}
	if err := b.Ready(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := b.Set(t.Context(), 37); err != nil || calls[len(calls)-1] != "7 i32 3 i32 37 i32 0 s16 com.android.shell" {
		t.Fatal(err, calls)
	}
	before := len(calls)
	if b.Set(t.Context(), 101) == nil || len(calls) != before {
		t.Fatal("range")
	}
	reply[binderSet] = "Result: Parcel(ffffffff 0000001a '....')\n"
	if b.Set(t.Context(), 10) == nil {
		t.Fatal("exception parcel")
	}
	reply[binderMax] = "Result: Parcel(00000000 0000000f '........')\n"
	other := &Binder{run: b.run}
	if !errors.Is(other.Ready(t.Context()), ErrFirmware) {
		t.Fatal("other firmware")
	}
}
