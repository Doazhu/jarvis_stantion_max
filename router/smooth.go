package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"syscall"
	"time"

	"jarvis-router/internal/volume"
)

var smooth *volume.Controller

func stopMusic(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	if controlSpotifyTV(ctx, pauseTV) == transportReply(pauseTV) {
		return nil
	}
	if librespotAlive() {
		signalSpotify(syscall.SIGSTOP)
		return nil
	}
	if mediaDaemon("pause") {
		return nil
	}
	return errors.New("pause_failed")
}

func volumeOut(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func volumeStatus(w http.ResponseWriter, r *http.Request) {
	if smooth == nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	volumeOut(w, http.StatusOK, smooth.Status(r.Context()))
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
	return kinds == 1 && (o.Percent == nil || *o.Percent >= 0 && *o.Percent <= 100) && (o.Delta == nil || *o.Delta >= -100 && *o.Delta <= 100 && *o.Delta != 0) &&
		(o.FadeS == nil || *o.FadeS >= 1 && *o.FadeS <= 3600) && (o.RampMS == nil || o.Percent != nil && (*o.RampMS == 0 || *o.RampMS >= 150 && *o.RampMS <= 1500))
}

func volumeChange(w http.ResponseWriter, r *http.Request) {
	var o volumeOrder
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256))
	d.DisallowUnknownFields()
	if smooth == nil || d.Decode(&o) != nil || d.Decode(&struct{}{}) != io.EOF || !o.valid() {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	var err error
	switch {
	case o.Percent != nil:
		length := time.Duration(-1)
		if o.RampMS != nil {
			length = time.Duration(*o.RampMS) * time.Millisecond
		}
		_, err = smooth.To(r.Context(), *o.Percent, length)
	case o.Delta != nil:
		_, err = smooth.By(r.Context(), *o.Delta)
	case o.FadeS != nil:
		err = smooth.FadeOut(r.Context(), time.Duration(*o.FadeS)*time.Second, stopMusic)
	default:
		smooth.Stop()
	}
	status := smooth.Status(r.Context())
	if err != nil {
		status.OK, status.Error = false, "Громкость не изменена"
		if errors.Is(err, volume.ErrOff) {
			status.Error = err.Error()
		}
	}
	volumeOut(w, http.StatusOK, status)
}
