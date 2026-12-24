package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"regexp"
	"strings"
	"unicode"
)

const stateName = "jarvis_state.json"

type voiceState struct {
	Owner     string   `json:"owner"`
	Mode      string   `json:"mode"`
	Profanity string   `json:"profanity"`
	Openings  []string `json:"recent_openings"`
	Jokes     []string `json:"recent_jokes"`
	Address   string   `json:"last_addressing"`
	Projects  []string `json:"active_projects"`
}

func shortText(s string, n int) string {
	words := strings.Fields(s)
	r := []rune(strings.Join(words, " "))
	return strings.TrimSpace(string(r[:min(len(r), n)]))
}

func bounded(values []string, count, size int) []string {
	out := make([]string, 0, count)
	for _, v := range values[max(0, len(values)-count):] {
		if v = shortText(v, size); v != "" {
			out = append(out, v)
		}
	}
	return out
}

func normalizeState(st voiceState) voiceState {
	st.Owner = shortText(st.Owner, 64)
	st.Mode = shortText(st.Mode, 32)
	switch st.Profanity {
	case "free", "contextual", "off", "mirror":
	default:
		st.Profanity = "off"
	}
	st.Address = strings.ToLower(st.Address)
	switch st.Address {
	case "сэр", "хозяин", "босс", "шеф":
	default:
		st.Address = ""
	}
	st.Openings = bounded(st.Openings, 8, 60)
	st.Jokes = bounded(st.Jokes, 5, 60)
	st.Projects = bounded(st.Projects, 16, 128)
	return st
}

// Never replace an unreadable or partly edited file with defaults.
func (s *personaStore) refreshState(root *os.Root) error {
	data, err := readSmall(root, stateName)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var st voiceState
	if err = json.Unmarshal(data, &st); err != nil || strings.TrimSpace(st.Owner) == "" {
		return os.ErrInvalid
	}
	s.state = normalizeState(st)
	return nil
}

func writeState(root *os.Root, state voiceState) error {
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	if len(data)+1 > maxPersonaBytes {
		return os.ErrInvalid
	}
	tmp := fmt.Sprintf(".%s.%016x", stateName, rand.Uint64())
	f, err := root.OpenFile(tmp, os.O_EXCL|os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer root.Remove(tmp)
	if err = f.Chmod(0600); err == nil {
		_, err = f.Write(append(data, '\n'))
	}
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if err = root.Rename(tmp, stateName); err != nil {
		return err
	}
	dir, err := root.Open(".")
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}

var (
	addressRE = regexp.MustCompile(`(?i)(?:^|[,.!?…:—]\s*|(?:да|нет|конечно)\s+)(сэр|хозяин|босс|шеф)(?:$|[\s,!?…:.—])`)
	jokeRE    = regexp.MustCompile(`(?i)(?:шутк|пошут|анекдот|сарказ|ирони|смешн|шучу|спойлер|аплодисмент|барабанн.{1,4}дроб)`)
)

func snippet(text string) string {
	// At most a short lead-in. Only the assistant's answer enters state.
	sentence, _, _ := strings.Cut(text, "\n")
	if stop := strings.IndexAny(sentence, ".!?…"); stop >= 0 {
		sentence = sentence[:stop]
	}
	words := strings.Fields(sentence)
	return shortText(strings.Join(words[:min(7, len(words))], " "), 60)
}

func remember(values []string, fragment string, limit int) []string {
	out := make([]string, 0, limit+1)
	for _, v := range values {
		if !strings.EqualFold(v, fragment) {
			out = append(out, v)
		}
	}
	if fragment != "" {
		out = append(out, fragment)
	}
	return out[max(0, len(out)-limit):]
}

func (s *personaStore) update(fn func(*voiceState)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	root, err := s.open()
	if err != nil {
		return err
	}
	defer root.Close()
	if err = s.refreshState(root); err != nil {
		return err
	}
	st := s.state
	fn(&st)
	s.state = normalizeState(st)
	return writeState(root, s.state)
}

func (s *personaStore) record(answer string, humor bool) error {
	return s.update(func(st *voiceState) {
		st.Openings = remember(st.Openings, snippet(answer), 8)
		st.Address = ""
		if m := addressRE.FindStringSubmatch(answer); m != nil {
			st.Address = strings.ToLower(m[1])
		}
		if humor || jokeRE.MatchString(answer) {
			parts := strings.FieldsFunc(answer, func(r rune) bool { return strings.ContainsRune(".!?…", r) })
			for i := len(parts) - 1; i >= 0; i-- {
				if v := strings.TrimFunc(parts[i], unicode.IsSpace); v != "" {
					st.Jokes = remember(st.Jokes, snippet(v), 5)
					break
				}
			}
		}
	})
}

func (s *personaStore) counts() (int, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.state.Openings), len(s.state.Jokes)
}
