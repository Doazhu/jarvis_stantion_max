package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"jarvis-router/internal/providers"
	"jarvis-router/internal/routing"
)

func putCopy(name string, b []byte) error {
	f, err := os.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	return err
}
func renderDefault(def string) error {
	b, err := os.ReadFile("/data/quasar-bridge/config.json")
	if err != nil {
		return err
	}
	rendered, err := routing.Prepare(b, spotifyTVAliasPattern, def)
	if err != nil {
		return err
	}
	return putCopy("bridge-next.json", append(rendered, '\n'))
}

func prepareCopies(selection string) error {
	if !providers.ValidModel(providers.Primary, selection) {
		return os.ErrInvalid
	}
	// Work only on private copies, never import an old transport or print a field.
	base := "../orig"
	b, err := os.ReadFile(filepath.Join(base, "router.json"))
	if err != nil {
		return err
	}
	var old struct {
		Listen     string `json:"listen"`
		DataDir    string `json:"data_dir"`
		PersonaDir string `json:"persona_dir"`
		Metrics    bool   `json:"metrics_enabled"`
		Token      string `json:"status_token"`
		Spotify    bool   `json:"spotify_enabled"`
	}
	cfg := defaults()
	if json.Unmarshal(b, &old) != nil || old.Listen != cfg.Listen || (old.PersonaDir != "" && old.PersonaDir != cfg.PersonaDir) || (old.DataDir != "" && old.DataDir != cfg.DataDir) {
		return os.ErrInvalid
	}
	cfg.PrimaryModel = selection
	cfg.StatusToken = old.Token
	cfg.MetricsEnabled = old.Metrics
	cfg.SpotifyEnabled = old.Spotify
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	b, err = os.ReadFile(filepath.Join(base, "config.json"))
	if err != nil {
		return err
	}
	bridge, err := routing.Prepare(b, spotifyTVAliasPattern, "llm")
	if err != nil {
		return err
	}
	state, err := os.ReadFile(filepath.Join(base, stateName))
	if err != nil {
		return err
	}
	var m map[string]json.RawMessage
	if json.Unmarshal(state, &m) != nil || string(m["profanity"]) != `"contextual"` {
		return os.ErrInvalid
	}
	m["profanity"] = json.RawMessage(`"mirror"`)
	state, err = json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	// Keep the installed deep prompt byte-for-byte, and only change the state mode.
	if err = os.Mkdir("persona", 0700); err != nil {
		return err
	}
	files := map[string][]byte{"router.json": append(data, '\n'), "config.json": append(bridge, '\n'), "persona/" + stateName: append(state, '\n')}
	for _, name := range []string{"core_jarvis.md", "primary_core.md", "advanced_core.md"} {
		if name == "advanced_core.md" {
			b, err = os.ReadFile(filepath.Join(base, name))
		} else {
			b, err = factoryPrompts.ReadFile("persona/" + name)
		}
		if err != nil {
			return err
		}
		files["persona/"+name] = b
	}
	for name, v := range files {
		if err = putCopy(name, v); err != nil {
			return err
		}
	}
	fmt.Println("prepared=true rule0=spotify rule1=think rule2=yandex default_route=llm classifier=false refusal=false conversation_log=false profanity=mirror")
	return nil
}
