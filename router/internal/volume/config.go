package volume

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
)

const (
	Station = "station"
	Even    = "even"
	Limit   = 4 << 10
)

var ErrConfig = errors.New("smooth-audio: недопустимая настройка")

type Duck struct {
	Enabled bool `json:"enabled"`
	Percent int  `json:"percent"`
	DownMS  int  `json:"down_ms"`
	UpMS    int  `json:"up_ms"`
}

type Config struct {
	Version int    `json:"version"`
	Enabled bool   `json:"enabled"`
	Scale   string `json:"scale"`
	Tens    bool   `json:"tens"`
	Nudge   int    `json:"nudge"`
	RampMS  int    `json:"ramp_ms"`
	StartMS int    `json:"start_ms"`
	PauseMS int    `json:"pause_ms"`
	TrackMS int    `json:"track_ms"`
	SleepS  int    `json:"sleep_s"`
	Ceiling int    `json:"ceiling"`
	Duck    Duck   `json:"duck"`
}

func Default() Config {
	return Config{Version: 1, Scale: Station, Tens: true, Nudge: 5, RampMS: 400, StartMS: 500, PauseMS: 300, TrackMS: 250, SleepS: 30, Ceiling: 60, Duck: Duck{Percent: 35, DownMS: 200, UpMS: 700}}
}

func ramp(ms int) bool { return ms == 0 || ms >= 150 && ms <= 1500 }

func (c Config) valid() bool {
	return c.Version == 1 && (c.Scale == Station || c.Scale == Even) && c.Nudge >= 1 && c.Nudge <= 20 &&
		ramp(c.RampMS) && ramp(c.StartMS) && ramp(c.PauseMS) && ramp(c.TrackMS) && c.SleepS >= 5 && c.SleepS <= 3600 && c.Ceiling >= 10 && c.Ceiling <= Max &&
		c.Duck.Percent >= 0 && c.Duck.Percent <= 100 && ramp(c.Duck.DownMS) && ramp(c.Duck.UpMS)
}

func Parse(raw []byte) (Config, error) {
	var c Config
	if len(raw) == 0 || len(raw) > Limit {
		return c, ErrConfig
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&c) != nil || !c.valid() {
		return Config{}, ErrConfig
	}
	if _, err := d.Token(); err != io.EOF {
		return Config{}, ErrConfig
	}
	return c, nil
}
