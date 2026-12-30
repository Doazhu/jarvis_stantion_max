package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"time"
)

// Private hub-only configuration. A web request cannot supply coordinates,
// an endpoint, credentials, or a replacement weather reading.
type weatherLocation struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

func (p weatherLocation) valid() bool {
	return p.Latitude >= -90 && p.Latitude <= 90 && p.Longitude >= -180 && p.Longitude <= 180
}

type clockWeather struct {
	Temp float64 `json:"temp_c"`
	At   int64   `json:"at"`
	Code int     `json:"code"`
	Day  bool    `json:"day"`
}

func (w *clockWeather) expiry() time.Time { return time.Unix(w.At, 0).Add(time.Hour) }

func (w *clockWeather) fresh(now time.Time) bool {
	return w != nil && conditionsByCode[w.Code].name != "" && w.Temp >= -90 && w.Temp <= 70 && w.At >= now.Unix()-3600 && w.At <= now.Unix()+300 && now.Before(w.expiry())
}

func parseTemperature(b []byte, now time.Time) *clockWeather {
	var x struct {
		Current struct {
			Temp *float64 `json:"temperature_2m"`
			Code *int     `json:"weather_code"`
			Day  *int     `json:"is_day"`
			At   int64    `json:"time"`
		} `json:"current"`
		Units struct {
			Temp string `json:"temperature_2m"`
			Code string `json:"weather_code"`
			Time string `json:"time"`
		} `json:"current_units"`
	}
	if len(b) > 8192 || json.Unmarshal(b, &x) != nil || x.Current.Temp == nil || x.Units.Temp != "°C" || x.Units.Time != "unixtime" {
		return nil
	}
	if x.Current.Code == nil || x.Current.Day == nil || *x.Current.Day < 0 || *x.Current.Day > 1 || x.Units.Code != "wmo code" {
		return nil
	}
	w := &clockWeather{Temp: *x.Current.Temp, At: x.Current.At, Code: *x.Current.Code, Day: *x.Current.Day == 1}
	if !w.fresh(now) {
		return nil
	}
	return w
}

func fetchTemperature(ctx context.Context, p weatherLocation) *clockWeather {
	if !p.valid() {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	// Use Termux's CA store. Keep location out of argv, logs and the wire.
	c := exec.CommandContext(ctx, prefix+"/bin/curl", "-q", "-fsS", "--proto", "=https", "--connect-timeout", "5", "--max-time", "10", "--max-filesize", "8192", "--config", "-")
	c.Env = []string{"HOME=" + home, "PREFIX=" + prefix, "PATH=" + prefix + "/bin:/system/bin"}
	c.Stdin = strings.NewReader(fmt.Sprintf("url = \"https://api.open-meteo.com/v1/forecast?latitude=%.5f&longitude=%.5f&current=temperature_2m,weather_code,is_day&timeformat=unixtime&temperature_unit=celsius\"\n", p.Latitude, p.Longitude))
	b, err := c.Output()
	if err != nil {
		return nil
	}
	return parseTemperature(b, time.Now())
}

// Only the private hub-to-agent channel may ask for demand or send a sample.
func (s *studioOutput) updateWeather(data []byte, now time.Time) Reply {
	want := s.clock != nil && !s.reset && slices.Contains(s.clock.dial.Widgets, "temp")
	if len(data) > 0 {
		var w clockWeather
		if !requireExact(data, &w) || !w.fresh(now) {
			return outcome(errData)
		}
		if want && (!s.weather.fresh(now) || w.At >= s.weather.At) && (s.weather == nil || w != *s.weather) {
			s.weather = &w
			s.clock.dirty = true
		}
	}
	return done(want)
}

func serveClockWeather(ctx context.Context, dir string, call Invoke) {
	b, err := safeRead(dir+"/clock-weather.json", 256, 0600)
	var p weatherLocation
	if err != nil || !requireExact(b, &p) || !p.valid() {
		return
	}
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	var next time.Time
	var cached *clockWeather
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			q := Request{Op: "clock-weather", Confirm: "clock-weather"}
			if cached.fresh(now) {
				q.Data, _ = json.Marshal(cached)
			}
			r := call(q)
			var want bool
			if !r.OK || !strict(r.Data, &want) || !want || now.Before(next) {
				continue
			}
			next = now.Add(time.Minute)
			if w := fetchTemperature(ctx, p); w != nil {
				cached = w
				next = now.Add(15 * time.Minute)
				q.Data, _ = json.Marshal(w)
				call(q)
			}
		}
	}
}
