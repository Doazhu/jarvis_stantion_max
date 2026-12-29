package volume

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"
)

var (
	ErrOff     = errors.New("Плавная громкость выключена в настройках")
	ErrMoved   = errors.New("Громкость изменили во время перехода")
	ErrRefused = errors.New("Станция не подтвердила громкость")
	ErrBusy    = errors.New("Уже идёт плавное выключение")
)

type Backend interface {
	Ready(context.Context) error
	Get(context.Context) (int, error)
	Set(context.Context, int) error
}

type Status struct {
	OK       bool     `json:"ok"`
	Set      bool     `json:"configured"`
	Enabled  bool     `json:"enabled"`
	Index    *int     `json:"index"`
	Steps    int      `json:"steps"`
	Percent  *int     `json:"percent"`
	Ceiling  int      `json:"ceiling"`
	Target   *int     `json:"target"`
	DB       *float64 `json:"db"`
	Register *int     `json:"register"`
	Ramping  bool     `json:"ramping"`
	Error    string   `json:"error"`
}

type job struct {
	cancel context.CancelFunc
	done   chan struct{}
	fading bool
}

type Controller struct {
	path    string
	backend Backend
	turn    sync.Mutex
	mu      sync.Mutex
	cfg     Config
	present bool
	fault   string
	target  *int
	home    *int
	job     *job
	serial  int
}

func New(path string, backend Backend) *Controller {
	c := &Controller{path: path, backend: backend, cfg: Default()}
	c.Reload()
	return c
}

func (c *Controller) Reload() {
	if c == nil {
		return
	}
	cfg, present, fault := Default(), false, ""
	info, err := os.Lstat(c.path)
	switch {
	case errors.Is(err, os.ErrNotExist):
	case err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() > Limit:
		present, fault = true, "Неверные права файла настроек звука"
	default:
		present = true
		raw, err := os.ReadFile(c.path)
		if err == nil {
			cfg, err = Parse(raw)
		}
		if err != nil {
			cfg, fault = Default(), "Ошибка в файле настроек звука"
		}
	}
	c.mu.Lock()
	c.cfg, c.present, c.fault = cfg, present, fault
	c.mu.Unlock()
	if !cfg.Enabled {
		c.Stop()
	}
}

func (c *Controller) config() (Config, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.cfg, c.present && c.fault == ""
}

func (c *Controller) Present() bool {
	if c == nil {
		return false
	}
	_, ok := c.config()
	return ok
}

func (c *Controller) Enabled() bool {
	if c == nil {
		return false
	}
	cfg, ok := c.config()
	return ok && cfg.Enabled
}

func (c *Controller) Ducking() bool {
	if c == nil {
		return false
	}
	cfg, ok := c.config()
	return ok && cfg.Enabled && cfg.Duck.Enabled
}

func (c *Controller) Status(ctx context.Context) Status {
	c.mu.Lock()
	s := Status{OK: true, Set: c.present, Enabled: c.present && c.cfg.Enabled, Steps: Max, Ceiling: c.cfg.Ceiling, Target: c.target, Error: c.fault, Ramping: c.job != nil}
	scale := c.cfg.Scale
	c.mu.Unlock()
	index, err := c.backend.Get(ctx)
	if err != nil {
		if s.Error == "" {
			s.Error = "Громкость Станции не читается"
		}
		return s
	}
	percent := Percent(index, scale)
	s.Index, s.Percent = &index, &percent
	if s.Target != nil && !s.Ramping && Index(*s.Target, scale) != index {
		s.Target = nil
	}
	if index > 0 {
		db, reg := StationDB(index), Register(index)
		s.DB, s.Register = &db, &reg
	}
	return s
}

func (c *Controller) halt() {
	c.mu.Lock()
	j := c.job
	c.job = nil
	c.serial++
	c.mu.Unlock()
	if j != nil {
		j.cancel()
		<-j.done
	}
}

func (c *Controller) hold(index int) {
	c.mu.Lock()
	c.home = &index
	c.mu.Unlock()
}

func (c *Controller) release() {
	c.mu.Lock()
	c.home = nil
	c.mu.Unlock()
}

func (c *Controller) meant(index int) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.home != nil {
		return *c.home
	}
	return index
}

func (c *Controller) note(err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.fault = ""
	if err != nil && !errors.Is(err, context.Canceled) {
		c.fault = err.Error()
		if !errors.Is(err, ErrMoved) && !errors.Is(err, ErrRefused) {
			c.fault = "Команда громкости не прошла"
		}
	}
}

func pause(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func (c *Controller) walk(ctx context.Context, from int, steps []Step) error {
	start, last, seen := time.Now(), from, time.Now()
	for _, step := range steps {
		if err := pause(ctx, step.At-time.Since(start)); err != nil {
			return err
		}
		if time.Since(seen) >= 200*time.Millisecond {
			now, err := c.backend.Get(ctx)
			if err != nil {
				return err
			}
			if now != last {
				c.release()
				return ErrMoved
			}
			seen = time.Now()
		}
		if late := time.Since(start) - step.At; late > 0 && step.Index > last {
			start = start.Add(late)
		}
		if err := c.backend.Set(ctx, step.Index); err != nil {
			return err
		}
		last = step.Index
	}
	if len(steps) == 0 {
		return nil
	}
	now, err := c.backend.Get(ctx)
	if err == nil && now != last {
		return ErrRefused
	}
	return err
}

func (c *Controller) begin(fading bool, run func(context.Context) error) *job {
	ctx, cancel := context.WithCancel(context.Background())
	j := &job{cancel: cancel, done: make(chan struct{}), fading: fading}
	c.mu.Lock()
	c.job = j
	c.mu.Unlock()
	go func() {
		defer close(j.done)
		defer cancel()
		err := run(ctx)
		c.note(err)
		c.mu.Lock()
		if c.job == j {
			c.job = nil
		}
		c.mu.Unlock()
	}()
	return j
}

func (c *Controller) open(ctx context.Context) (Config, int, error) {
	if c == nil {
		return Config{}, 0, ErrOff
	}
	cfg, ok := c.config()
	if !ok || !cfg.Enabled {
		return cfg, 0, ErrOff
	}
	if err := c.backend.Ready(ctx); err != nil {
		return cfg, 0, err
	}
	index, err := c.backend.Get(ctx)
	return cfg, index, err
}

func (c *Controller) aim(percent int) {
	c.mu.Lock()
	c.target = &percent
	c.mu.Unlock()
}

func (c *Controller) To(ctx context.Context, percent int, length time.Duration) (int, error) {
	return c.move(ctx, func(int) int { return percent }, length)
}

func (c *Controller) By(ctx context.Context, delta int) (int, error) {
	return c.move(ctx, func(now int) int { return now + delta }, -1)
}

func (c *Controller) move(ctx context.Context, pick func(int) int, length time.Duration) (int, error) {
	if c == nil {
		return 0, ErrOff
	}
	c.turn.Lock()
	defer c.turn.Unlock()
	cfg, from, err := c.open(ctx)
	if err != nil {
		return 0, err
	}
	home := c.meant(from)
	base := Percent(home, cfg.Scale)
	c.mu.Lock()
	if c.job != nil && c.home == nil && c.target != nil {
		base = *c.target
	}
	c.mu.Unlock()
	percent := clamp(pick(base), 0, Max)
	index := Index(percent, cfg.Scale)
	if top := max(cfg.Ceiling, home); index > top {
		index, percent = top, Percent(top, cfg.Scale)
	}
	c.halt()
	if from, err = c.backend.Get(ctx); err != nil {
		return 0, err
	}
	if length < 0 {
		length = time.Duration(cfg.RampMS) * time.Millisecond
	}
	c.release()
	c.aim(percent)
	steps := Plan(from, index, min(length, 1500*time.Millisecond), Tick)
	if len(steps) == 0 {
		c.note(nil)
		return percent, nil
	}
	c.begin(false, func(ctx context.Context) error { return c.walk(ctx, from, steps) })
	return percent, nil
}

func (c *Controller) FadeOut(ctx context.Context, length time.Duration, stop func(context.Context) error) error {
	if c == nil {
		return ErrOff
	}
	c.turn.Lock()
	defer c.turn.Unlock()
	if _, _, err := c.open(ctx); err != nil {
		return err
	}
	c.halt()
	from, err := c.backend.Get(ctx)
	if err != nil {
		return err
	}
	home := c.meant(from)
	c.hold(home)
	c.begin(true, func(ctx context.Context) error {
		if from > 1 {
			if err := c.walk(ctx, from, Plan(from, 1, length, Tick)); err != nil {
				return err
			}
		}
		if err := stop(ctx); err != nil {
			return err
		}
		return c.back(ctx, home, 300*time.Millisecond, 0)
	})
	return nil
}

func (c *Controller) back(ctx context.Context, home int, wait, length time.Duration) error {
	if err := pause(ctx, wait); err != nil {
		return err
	}
	now, err := c.backend.Get(ctx)
	if err != nil {
		return err
	}
	if err = c.walk(ctx, now, Plan(now, home, length, Tick)); err == nil {
		c.release()
	}
	return err
}

func (c *Controller) Stop() {
	if c == nil {
		return
	}
	c.turn.Lock()
	defer c.turn.Unlock()
	c.halt()
	c.mu.Lock()
	home := c.home
	c.mu.Unlock()
	if home != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		c.note(c.back(ctx, *home, 0, 0))
	}
}

func (c *Controller) Duck(ctx context.Context, percent int) (func(context.Context) error, error) {
	if c == nil {
		return nil, ErrOff
	}
	c.turn.Lock()
	defer c.turn.Unlock()
	cfg, from, err := c.open(ctx)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	fading := c.job != nil && c.job.fading
	c.mu.Unlock()
	if fading {
		return nil, ErrBusy
	}
	c.halt()
	if from, err = c.backend.Get(ctx); err != nil {
		return nil, err
	}
	home := c.meant(from)
	low := Index(Percent(home, cfg.Scale)*clamp(percent, 0, 100)/100, cfg.Scale)
	if low >= from {
		return func(context.Context) error { return nil }, nil
	}
	low = max(low, 1)
	c.hold(home)
	down := Plan(from, low, time.Duration(cfg.Duck.DownMS)*time.Millisecond, Tick)
	c.begin(false, func(ctx context.Context) error { return c.walk(ctx, from, down) })
	c.mu.Lock()
	serial := c.serial
	c.mu.Unlock()
	return func(ctx context.Context) error {
		c.turn.Lock()
		defer c.turn.Unlock()
		c.mu.Lock()
		same, j := c.serial == serial, c.job
		c.mu.Unlock()
		if !same {
			return nil
		}
		if j != nil {
			select {
			case <-j.done:
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		if now, err := c.backend.Get(ctx); err != nil || now != low {
			c.release()
			return err
		}
		c.begin(false, func(ctx context.Context) error {
			return c.back(ctx, home, 0, time.Duration(cfg.Duck.UpMS)*time.Millisecond)
		})
		return nil
	}, nil
}

type Edge int

const (
	Pausing Edge = iota
	Skipping
	Starting
)

func (c *Controller) Around(ctx context.Context, edge Edge, action func() string) string {
	if !c.Enabled() {
		return action()
	}
	c.turn.Lock()
	defer c.turn.Unlock()
	cfg, from, err := c.open(ctx)
	if err != nil {
		return action()
	}
	down, up, wait := cfg.PauseMS, 0, 300*time.Millisecond
	switch edge {
	case Skipping:
		down, up, wait = cfg.TrackMS, cfg.TrackMS, 0
	case Starting:
		down, up, wait = 0, cfg.StartMS, 0
	}
	if down == 0 && up == 0 {
		return action()
	}
	c.halt()
	if from, err = c.backend.Get(ctx); err != nil || c.meant(from) <= 1 {
		return action()
	}
	home := c.meant(from)
	c.hold(home)
	if quiet := c.walk(ctx, from, Plan(from, 1, time.Duration(down)*time.Millisecond, Tick)); errors.Is(quiet, ErrMoved) {
		return action()
	}
	text := action()
	c.begin(false, func(ctx context.Context) error {
		return c.back(ctx, home, wait, time.Duration(up)*time.Millisecond)
	})
	return text
}

func (c *Controller) Voice(ctx context.Context, text string, stop func(context.Context) error) (string, bool) {
	if !c.Present() {
		return "", false
	}
	cfg, _ := c.config()
	cmd := Understand(text, cfg)
	if cmd.Kind == None {
		return "", false
	}
	var percent int
	var err error
	switch cmd.Kind {
	case Ask:
		s := c.Status(ctx)
		if s.Percent == nil {
			return "Не вижу громкость Станции.", true
		}
		return fmt.Sprintf("Громкость %d %s.", *s.Percent, word(*s.Percent)), true
	case Set:
		percent, err = c.To(ctx, cmd.Value, -1)
	case Shift:
		percent, err = c.By(ctx, cmd.Value)
	case Fade:
		if err = c.FadeOut(ctx, cmd.Length, stop); err == nil {
			return "Плавно выключаю музыку за " + spoken(cmd.Length) + ".", true
		}
	}
	switch {
	case errors.Is(err, ErrOff):
		return "Плавная громкость выключена в панели.", true
	case err != nil:
		return "Не удалось изменить громкость.", true
	}
	line := fmt.Sprintf("Громкость %d %s.", percent, word(percent))
	if cmd.Kind == Set && percent < cmd.Value {
		line += " Выше не пускает потолок из панели."
	}
	return line, true
}

func plural(n int, one, few, many string) string {
	switch {
	case n%100 >= 11 && n%100 <= 14:
		return many
	case n%10 == 1:
		return one
	case n%10 >= 2 && n%10 <= 4:
		return few
	}
	return many
}

func word(n int) string { return plural(n, "процент", "процента", "процентов") }

func spoken(d time.Duration) string {
	if d%time.Minute == 0 {
		n := int(d / time.Minute)
		return fmt.Sprintf("%d %s", n, plural(n, "минуту", "минуты", "минут"))
	}
	n := int(d / time.Second)
	return fmt.Sprintf("%d %s", n, plural(n, "секунду", "секунды", "секунд"))
}
