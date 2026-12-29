// Package options has no network client, subprocesses, listeners or device I/O.
// Configuration never contains executable instructions or filesystem paths.
package options

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

const Dir = "/data/local/jarvis-options"
const Name = "customizations.json"
const MaxBytes = 16 << 10

type Flag struct {
	Enabled bool `json:"enabled"`
}
type Preview struct {
	Enabled    bool   `json:"enabled"`
	Ring       string `json:"ring_color"`
	Clock      string `json:"clock_color"`
	Brightness int    `json:"brightness_pct"`
}
type Night struct {
	Enabled    bool   `json:"enabled"`
	Start      string `json:"start"`
	End        string `json:"end"`
	Volume     int    `json:"volume_preview_pct"`
	Brightness int    `json:"brightness_preview_pct"`
}
type Speech struct {
	Enabled bool   `json:"enabled"`
	Style   string `json:"style"`
}
type Word struct {
	From string `json:"from"`
	To   string `json:"to"`
}
type Pronunciation struct {
	Enabled bool   `json:"enabled"`
	Words   []Word `json:"words"`
}
type Item struct {
	Enabled bool   `json:"enabled"`
	Phrase  string `json:"phrase"`
	Reply   string `json:"reply"`
}
type Macros struct {
	Enabled bool   `json:"enabled"`
	Items   []Item `json:"items"`
}
type Config struct {
	Version       int             `json:"version"`
	Status        Flag            `json:"status"`
	Preview       Preview         `json:"preview"`
	Night         Night           `json:"night"`
	Guest         Flag            `json:"guest"`
	Speech        Speech          `json:"speech"`
	Greeting      Flag            `json:"greeting"`
	Pronunciation Pronunciation   `json:"pronunciation"`
	Macros        Macros          `json:"macros"`
	Display       json.RawMessage `json:"display,omitempty"`
	Ring          json.RawMessage `json:"ring,omitempty"`
}

type Scope uint8

const (
	Green Scope = iota
	GuestSpeech
	All
)

// Selected explicitly at build time. An edited JSON cannot expand the approved set.
var edition = "green"

func BuildScope() Scope {
	switch edition {
	case "voice":
		return All
	case "guest-speech":
		return GuestSpeech
	}
	return Green
}
func (s Scope) String() string {
	switch s {
	case Green:
		return "green"
	case GuestSpeech:
		return "guest-speech"
	case All:
		return "voice"
	}
	return "unsupported"
}

var opaque = reflect.TypeFor[json.RawMessage]()

var errShape = errors.New("schema_v1_invalid")
var errScope = errors.New("feature_not_approved")

// Consume the exact schema first. encoding/json alone accepts duplicate keys,
// case-insensitive field names, missing booleans and null in scalar fields.
func checkShape(d *json.Decoder, t reflect.Type) error {
	tok, e := d.Token()
	if e != nil || tok == nil {
		return errShape
	}
	switch t.Kind() {
	case reflect.Struct:
		if tok != json.Delim('{') {
			return errShape
		}
		fields := map[string]reflect.Type{}
		optional := 0
		for i := 0; i < t.NumField(); i++ {
			v := t.Field(i)
			name, _, _ := strings.Cut(v.Tag.Get("json"), ",")
			fields[name] = v.Type
			if v.Type == opaque {
				optional++
			}
		}
		for d.More() {
			k, e := d.Token()
			s, ok := k.(string)
			if e != nil || !ok || fields[s] == nil {
				return errShape
			}
			if fields[s] == opaque {
				var raw json.RawMessage
				if d.Decode(&raw) != nil || !bytes.HasPrefix(bytes.TrimSpace(raw), []byte("{")) {
					return errShape
				}
				optional--
			} else if e = checkShape(d, fields[s]); e != nil {
				return e
			}
			delete(fields, s)
		}
		end, e := d.Token()
		if e != nil || end != json.Delim('}') || len(fields) != optional {
			return errShape
		}
	case reflect.Slice:
		if tok != json.Delim('[') {
			return errShape
		}
		for i := 0; d.More(); i++ {
			if i >= 32 {
				return errShape
			}
			if e = checkShape(d, t.Elem()); e != nil {
				return e
			}
		}
		end, e := d.Token()
		if e != nil || end != json.Delim(']') {
			return errShape
		}
	case reflect.String:
		v, ok := tok.(string)
		if !ok || strings.ContainsRune(v, utf8.RuneError) {
			return errShape
		}
	case reflect.Bool:
		if _, ok := tok.(bool); !ok {
			return errShape
		}
	case reflect.Int:
		if _, ok := tok.(json.Number); !ok {
			return errShape
		}
	default:
		return errShape
	}
	return nil
}

func Parse(b []byte, scope Scope) (Config, error) {
	var c Config
	if len(b) == 0 || len(b) > MaxBytes || !utf8.Valid(b) {
		return c, errShape
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	if e := checkShape(dec, reflect.TypeOf(c)); e != nil {
		return c, e
	}
	if _, e := dec.Token(); e != io.EOF || json.Unmarshal(b, &c) != nil {
		return Config{}, errShape
	}
	if e := c.Validate(scope); e != nil {
		return Config{}, e
	}
	return c, nil
}

var color = regexp.MustCompile(`^#[a-fA-F0-9]{6}$`)
var clock = regexp.MustCompile(`^(?:[01][0-9]|2[0-3]):[0-5][0-9]$`)
var word = regexp.MustCompile(`^[A-Za-zА-Яа-яЁё]{1,32}$`)
var sounds = regexp.MustCompile(`^[А-Яа-яЁё]+(?:[ -][А-Яа-яЁё]+){0,3}$`)
var wake = regexp.MustCompile(`(?i)джарвис|алиса|яндекс|jarvis|alice|yandex`)

// Reserve a narrow vocabulary. No power, playback, volume, system, time,
// profile-changing, free-form command or shell actions are permitted here.
var allowedPhrases = map[string]bool{
	"проверка связи": true, "ты на связи": true, "дай знак": true, "слышно меня": true,
}
var allowedReplies = map[string]bool{
	"Я на связи.": true, "Слышу вас.": true, "На связи.": true, "Я здесь.": true,
}

func (c Config) Validate(scope Scope) error {
	if c.Version != 1 {
		return errShape
	}
	if scope != Green && scope != GuestSpeech && scope != All {
		return errScope
	}
	if scope == Green && (c.Guest.Enabled || c.Speech.Enabled) {
		return errScope
	}
	if scope != All && (c.Night.Enabled || c.Pronunciation.Enabled || c.Macros.Enabled || c.Greeting.Enabled) {
		return errScope
	}
	p := c.Preview
	if !color.MatchString(p.Ring) || !color.MatchString(p.Clock) || p.Brightness < 0 || p.Brightness > 100 {
		return errors.New("invalid_preview")
	}
	n := c.Night
	if !clock.MatchString(n.Start) || !clock.MatchString(n.End) || n.Start == n.End || n.Volume < 0 || n.Volume > 35 || n.Brightness < 0 || n.Brightness > 35 {
		return errors.New("invalid_night")
	}
	if c.Speech.Style != "brief" && c.Speech.Style != "detailed" {
		return errors.New("invalid_style")
	}
	if len(c.Pronunciation.Words) > 32 || len(c.Macros.Items) > len(allowedPhrases) {
		return errors.New("too_many_entries")
	}
	seen := map[string]bool{}
	for i, w := range c.Pronunciation.Words {
		k := strings.ToLower(w.From)
		if !word.MatchString(w.From) || !sounds.MatchString(w.To) || utf8.RuneCountInString(w.To) > 48 || seen[k] || wake.MatchString(w.To) || wake.MatchString(w.From) {
			return fmt.Errorf("invalid_word_%d", i)
		}
		seen[k] = true
	}
	seen = map[string]bool{}
	for i, it := range c.Macros.Items {
		if !allowedPhrases[it.Phrase] || !allowedReplies[it.Reply] || seen[it.Phrase] {
			return fmt.Errorf("invalid_macro_%d", i)
		}
		seen[it.Phrase] = true
	}
	return nil
}

// The Station is configured for Moscow. No reliance on Android's tzdata in /usr.
var moscow = time.FixedZone("MSK", 3*3600)

func (n Night) Active(t time.Time) bool {
	if !n.Enabled || n.Start == n.End {
		return false
	}
	hhmm := t.In(moscow).Format("15:04")
	if n.Start < n.End {
		return hhmm >= n.Start && hhmm < n.End
	}
	return hhmm >= n.Start || hhmm < n.End
}
