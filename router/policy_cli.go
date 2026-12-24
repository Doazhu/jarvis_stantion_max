package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"

	"jarvis-router/internal/options"
)

// A known-digest check on the existing local health endpoint. No config, hash,
// flags, prompts or user data are returned. Ordinary GET /healthz is unchanged.
// No writes or generation are reachable from this check.
func (a *App) health(w http.ResponseWriter, r *http.Request) {
	if want := r.Header.Get("X-Jarvis-Options-Check"); r.Method == "HEAD" && len(want) == 64 && a.settings != nil {
		cfg, got, e := a.settings.Snapshot()
		if e == nil && cfg.Status.Enabled && want == got {
			w.Header().Set("X-Jarvis-Options-Loaded", "yes")
		}
	}
	fmt.Fprintln(w, "ok")
}

// Local CLI only, executed before loading the provider config or credentials.
// This never listens on any port or sends a prompt. The audience calculation
// uses the real turn selector with a synthetic in-memory mirror profile.
func optionsCommand(dir string, scope options.Scope, op string, args []string, in io.Reader, out io.Writer) error {
	if op != "set" && len(args) != 0 {
		return os.ErrInvalid
	}
	st := options.New(dir, scope)
	switch op {
	case "set":
		if len(args) != 2 || (args[1] != "on" && args[1] != "off") {
			return os.ErrInvalid
		}
		if e := st.Set(args[0], args[1] == "on"); e != nil {
			return e
		}
	case "save", "validate":
		b, e := io.ReadAll(io.LimitReader(in, options.MaxBytes+1))
		if e != nil {
			return e
		}
		if _, e = options.Parse(b, scope); e != nil {
			return e
		}
		if op == "validate" {
			_, e = fmt.Fprintf(out, "valid=true scope=%s sha256=%x saved=false\n", scope, sha256.Sum256(b))
			return e
		}
		if e = options.Save(dir, b, scope); e != nil {
			return e
		}
	case "status":
	default:
		return os.ErrInvalid
	}
	cfg, hash, e := st.Snapshot()
	if e != nil {
		return e
	}
	meta := map[string]any{"valid": true, "scope": scope.String(), "sha256": hash, "version": cfg.Version, "api_calls": 0, "status": cfg.Status.Enabled}
	if cfg.Status.Enabled {
		p := newPersonaStore("")
		p.state.Profanity = "mirror"
		turn := p.turnForAudience("Блядь.", 0, cfg.Guest.Enabled)
		meta["mirror_probe"] = turn.mirror
		meta["effective_probe_profanity"] = turn.state.Profanity
		meta["flags"] = map[string]bool{
			"guest": cfg.Guest.Enabled, "night": cfg.Night.Enabled, "speech": cfg.Speech.Enabled,
			"greeting": cfg.Greeting.Enabled, "pronunciation": cfg.Pronunciation.Enabled, "macros": cfg.Macros.Enabled,
		}
	}
	return json.NewEncoder(out).Encode(meta)
}
