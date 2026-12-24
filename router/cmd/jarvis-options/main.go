// Command jarvis-options is a one-shot tool. It has no network code and no
// permission to execute commands. Only "save" writes the isolated JSON file.
package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"jarvis-router/internal/options"
)

func processes() map[string][]int {
	hits := map[string][]int{"jarvis-router": {}, "quasar-bridge": {}, "wakeword": {}}
	ds, _ := os.ReadDir("/proc")
	for _, d := range ds {
		pid, e := strconv.Atoi(d.Name())
		if e != nil || pid <= 0 || !d.IsDir() {
			continue
		}
		f, e := os.Open(filepath.Join("/proc", d.Name(), "comm"))
		if e != nil {
			continue
		}
		b, e := io.ReadAll(io.LimitReader(f, 64))
		f.Close()
		if e != nil {
			continue
		}
		key := strings.TrimSpace(string(b))
		if _, ok := hits[key]; ok {
			hits[key] = append(hits[key], pid)
		}
	}
	for _, ids := range hits {
		sort.Ints(ids)
	}
	return hits
}
func execute(args []string, dir string, in io.Reader, out io.Writer, scope options.Scope) error {
	if len(args) != 1 {
		return os.ErrInvalid
	}
	reply := map[string]any{"scope": scope.String(), "valid": true}
	switch args[0] {
	case "validate", "save":
		b, e := io.ReadAll(io.LimitReader(in, options.MaxBytes+1))
		if e != nil {
			return e
		}
		if _, e = options.Parse(b, scope); e != nil {
			return e
		}
		if args[0] == "save" {
			if e = options.Save(dir, b, scope); e != nil {
				return e
			}
		}
		reply["saved"] = args[0] == "save"
		reply["sha256"] = fmt.Sprintf("%x", sha256.Sum256(b))
	case "status", "preview":
		c, e := options.New(dir, scope).Load()
		if e != nil {
			return e
		}
		reply["version"] = c.Version
		if args[0] == "status" {
			reply["enabled"] = c.Status.Enabled
			if c.Status.Enabled {
				reply["pids"] = processes()
				reply["flags"] = map[string]bool{"guest": c.Guest.Enabled, "night": c.Night.Enabled, "speech": c.Speech.Enabled, "greeting": c.Greeting.Enabled, "macros": c.Macros.Enabled, "pronunciation": c.Pronunciation.Enabled, "preview": c.Preview.Enabled}
			}
		} else {
			reply["enabled"] = c.Preview.Enabled
			if c.Preview.Enabled {
				reply["preview"] = c.Preview
				reply["night_now"] = c.Night.Active(time.Now())
				reply["night_brightness_preview_pct"] = c.Night.Brightness
				reply["night_volume_preview_pct"] = c.Night.Volume
				reply["hardware_write"] = false
			}
		}
	default:
		return os.ErrInvalid
	}
	return json.NewEncoder(out).Encode(reply)
}
func main() {
	if e := execute(os.Args[1:], options.Dir, os.Stdin, os.Stdout, options.BuildScope()); e != nil {
		fmt.Fprintln(os.Stderr, "valid=false (validate|save < JSON, status, preview)")
		os.Exit(1)
	}
}
