package studio

import (
	"encoding/base64"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

const ConfigLimit = 40 << 10

var States = []string{"idle", "listening", "thinking", "speaking", "timer", "notify", "fallback", "guest", "night", "mute"}

var (
	hour  = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]$`)
	scene = regexp.MustCompile(`^(face|frames|[a-z][a-z0-9-]{0,31}/[a-z][a-z0-9-]{0,31})$`)
)

func as(err error, target any) bool { return errors.As(err, target) }

type Text struct {
	Value string `json:"value"`
	Speed int    `json:"speed"`
}

type Schedule struct {
	Enabled bool   `json:"enabled"`
	Start   string `json:"start"`
	End     string `json:"end"`
}

type Screen struct {
	Brightness int      `json:"brightness"`
	NightMax   int      `json:"night_max"`
	Schedule   Schedule `json:"schedule"`
}

// Dial is the only part of a draft needed by the autonomous display.
// Scenes, custom frames and ring settings stay on the hub.
type Dial struct {
	Clock   Clock    `json:"clock"`
	Widgets []string `json:"widgets"`
	RotateS int      `json:"rotate_s"`
	Text    Text     `json:"text"`
	Screen  Screen   `json:"screen"`
}

type State struct {
	Scene string `json:"scene"`
	Ring  Ring   `json:"ring"`
}

type Tune struct {
	Speed      int `json:"speed"`
	Brightness int `json:"brightness"`
}

type Frames struct {
	FPS   int      `json:"fps"`
	Fade  int      `json:"fade"`
	Items []string `json:"items"`
}

type Music struct {
	React bool   `json:"react"`
	Scene string `json:"scene"`
	Ring  Ring   `json:"ring"`
}

type Config struct {
	Version int              `json:"version"`
	Clock   Clock            `json:"clock"`
	Widgets []string         `json:"widgets"`
	RotateS int              `json:"rotate_s"`
	Text    Text             `json:"text"`
	Screen  Screen           `json:"screen"`
	States  map[string]State `json:"states"`
	Tunes   map[string]Tune  `json:"tunes"`
	Frames  Frames           `json:"frames"`
	Music   Music            `json:"music"`
}

func Parse(raw []byte) (Config, error) {
	var c Config
	if err := decode(raw, &c, ConfigLimit); err != nil {
		return Config{}, err
	}
	if err := c.check(); err != nil {
		return Config{}, err
	}
	return c, nil
}

func (c *Config) check() error {
	if c.Version != 1 {
		return wrong("version", "поддерживается версия 1")
	}
	if c.Widgets == nil {
		c.Widgets = []string{}
	}
	if err := (Dial{c.Clock, c.Widgets, c.RotateS, c.Text, c.Screen}).Validate(); err != nil {
		return err
	}
	if err := within("config", []bound{{"frames.fps", c.Frames.FPS, 1, 30}, {"frames.fade", c.Frames.Fade, 0, 100}}); err != nil {
		return err
	}
	if len(c.States) != len(States) {
		return wrong("states", "нужны все состояния: %s", strings.Join(States, ", "))
	}
	for _, name := range States {
		v, ok := c.States[name]
		if !ok {
			return wrong("states."+name, "нет настройки состояния")
		}
		if !scene.MatchString(v.Scene) {
			return wrong("states."+name+".scene", "face, frames или пакет/сцена")
		}
		if err := v.Ring.check("states." + name + ".ring"); err != nil {
			return err
		}
	}
	if len(c.Tunes) > 120 {
		return wrong("tunes", "не больше 120 сцен")
	}
	if c.Tunes == nil {
		c.Tunes = map[string]Tune{}
	}
	for name, v := range c.Tunes {
		if !scene.MatchString(name) || !strings.Contains(name, "/") {
			return wrong("tunes", "имя вида пакет/сцена")
		}
		if err := within("tunes."+name, []bound{{"speed", v.Speed, 1, 100}, {"brightness", v.Brightness, 0, 100}}); err != nil {
			return err
		}
	}
	if len(c.Frames.Items) > 8 {
		return wrong("frames.items", "не больше 8 кадров")
	}
	if c.Frames.Items == nil {
		c.Frames.Items = []string{}
	}
	for i, one := range c.Frames.Items {
		b, err := base64.StdEncoding.Strict().DecodeString(one)
		if err != nil || len(b) != Width*Height {
			return wrong(fmt.Sprintf("frames.items[%d]", i), "нужно 400 байт в base64")
		}
		for _, v := range b {
			if v > 100 {
				return wrong(fmt.Sprintf("frames.items[%d]", i), "яркость точки от 0 до 100")
			}
		}
	}
	if !scene.MatchString(c.Music.Scene) {
		return wrong("music.scene", "face, frames или пакет/сцена")
	}
	return c.Music.Ring.check("music.ring")
}

func (d Dial) Validate() error {
	if err := d.Clock.check("clock"); err != nil {
		return err
	}
	if err := widgets("face", d.Widgets, d.RotateS); err != nil {
		return err
	}
	if !Line(d.Text.Value, 80) {
		return wrong("text.value", "до 80 печатных знаков")
	}
	s := d.Screen
	if !hour.MatchString(s.Schedule.Start) || !hour.MatchString(s.Schedule.End) || s.Schedule.Start == s.Schedule.End {
		return wrong("screen.schedule", "два разных времени вида ЧЧ:ММ")
	}
	return within("config", []bound{{"text.speed", d.Text.Speed, 1, 100}, {"screen.brightness", s.Brightness, 0, 100}, {"screen.night_max", s.NightMax, 0, 100}})
}
