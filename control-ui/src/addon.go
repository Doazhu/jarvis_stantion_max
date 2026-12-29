package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"jarviscontrol/studio"
	"jarviscontrol/volume"
)

var builtinPacks = []string{"weather", "music", "jarvis", "faces"}

const (
	noVolume    = userError("Роутер ещё не умеет плавную громкость: нужна новая сборка роутера")
	volumeInput = 256
)

func addonKey(k string) bool { return k == "studio" || k == "addons" || k == "audio" }

func addonDefault(k string) []byte {
	switch k {
	case "studio":
		b, _ := ui.ReadFile("web/studio.json")
		return b
	case "addons":
		return []byte("{\"version\":1,\"packs\":[]}\n")
	}
	b, _ := json.Marshal(volume.Default())
	return b
}

func addonDoc(k string, b []byte) (any, error) {
	var v any
	var e error
	switch k {
	case "studio":
		v, e = studio.Parse(b)
	case "addons":
		v, e = studio.ParseAddons(b, builtinPacks)
	case "audio":
		if v, e = volume.Parse(b); e != nil {
			e = userError("Плавная громкость: лишнее, пропущенное или неверное поле")
		}
	default:
		return nil, errLimits
	}
	var p studio.Problem
	if errors.As(e, &p) {
		return nil, userError(p)
	}
	return v, e
}

func addonFull(k string, input []byte) ([]byte, error) {
	v, e := addonDoc(k, input)
	if e != nil {
		return nil, e
	}
	b, e := json.Marshal(v)
	if e != nil {
		return nil, e
	}
	if _, e = addonDoc(k, b); e != nil {
		return nil, e
	}
	return append(b, '\n'), nil
}

func packCheck(b []byte) Reply {
	p, e := studio.ParsePack(b)
	if e != nil {
		return outcome(userError(e.Error()))
	}
	for _, id := range builtinPacks {
		if p.ID == id {
			return outcome(userError("pack.id: имя занято встроенным набором"))
		}
	}
	return done(p)
}

func applyAudio() error {
	v, e := private("meta", nil)
	if e != nil {
		return e
	}
	if !v.AudioExt {
		return noVolume
	}
	_, e = private("refresh", nil)
	return e
}

type volumeOrder struct {
	Percent *int `json:"percent,omitempty"`
	Delta   *int `json:"delta,omitempty"`
	RampMS  *int `json:"ramp_ms,omitempty"`
	FadeS   *int `json:"fade_s,omitempty"`
	Stop    bool `json:"stop,omitempty"`
}

func (o volumeOrder) valid() bool {
	kinds := 0
	for _, set := range []bool{o.Percent != nil, o.Delta != nil, o.FadeS != nil, o.Stop} {
		if set {
			kinds++
		}
	}
	in := func(v *int, lo, hi int) bool { return v == nil || *v >= lo && *v <= hi }
	return kinds == 1 && in(o.Percent, 0, 100) && in(o.Delta, -100, 100) && (o.Delta == nil || *o.Delta != 0) && in(o.FadeS, 1, 3600) &&
		(o.RampMS == nil || o.Percent != nil && (*o.RampMS == 0 || in(o.RampMS, 150, 1500)))
}

type volumeState struct {
	OK       bool     `json:"ok"`
	Set      bool     `json:"configured"`
	Enabled  bool     `json:"enabled"`
	Index    *int     `json:"index"`
	Steps    int      `json:"steps"`
	Percent  *int     `json:"percent"`
	Target   *int     `json:"target"`
	DB       *float64 `json:"db"`
	Register *int     `json:"register"`
	Ramping  bool     `json:"ramping"`
	Error    string   `json:"error,omitempty"`
}

func volumeReply(res *http.Response) (volumeState, error) {
	var v volumeState
	switch {
	case res.StatusCode == http.StatusNotFound:
		return v, noVolume
	case res.StatusCode != http.StatusOK:
		return v, errConflict
	}
	if json.NewDecoder(io.LimitReader(res.Body, 2048)).Decode(&v) != nil {
		return v, errInvalid
	}
	if !v.OK {
		return v, userError("Станция не изменила громкость: управление выключено или регулятор недоступен")
	}
	return v, nil
}

func routerVolume(method string, body []byte) Reply {
	if !socketReady() {
		return outcome(errPerm)
	}
	req, _ := http.NewRequest(method, "http://control.internal/volume", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	res, e := unixClient.Do(req)
	if e != nil {
		return outcome(errUnavailable)
	}
	defer res.Body.Close()
	v, e := volumeReply(res)
	if e != nil {
		return outcome(e)
	}
	return done(v)
}

func setVolume(b []byte) Reply {
	var o volumeOrder
	if !strict(b, &o) || !o.valid() {
		return outcome(errData)
	}
	return routerVolume(http.MethodPost, packed(o))
}
