package options

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Match whole phrases only. Never remove an arbitrary prefix, negation, or
// question. The caller handles routing markers and protected routes first.
func (c Config) Local(text string) (string, bool) {
	if !(c.Macros.Enabled || c.Greeting.Enabled) || len(text) > 256 {
		return "", false
	}
	q := strings.ToLower(strings.Join(strings.Fields(text), " "))
	q = strings.TrimRight(q, " .!?…")
	if strings.HasPrefix(q, "джарвис, ") {
		q = strings.TrimPrefix(q, "джарвис, ")
	} else {
		q = strings.TrimPrefix(q, "джарвис ")
	}
	if c.Greeting.Enabled && q == "поприветствуй гостей" {
		return "Добро пожаловать. Рад вас слышать.", true
	}
	if c.Macros.Enabled {
		for _, m := range c.Macros.Items {
			if m.Enabled && m.Phrase == q && allowedPhrases[q] && allowedReplies[m.Reply] {
				return m.Reply, true
			}
		}
	}
	return "", false
}

// One pass over Unicode words. No recursive substitutions. A pathological
// expansion abandons only the dictionary, leaving the sanitized reply intact.
func (c Config) Speak(s string) string {
	if !c.Pronunciation.Enabled || len(s) == 0 || len(s) > 8192 {
		return s
	}
	words := c.Pronunciation.Words
	var out strings.Builder
	start, prev := -1, 0
	limit := len(s) + 512
	replace := func(end int) bool {
		if start < 0 {
			return true
		}
		token := s[start:end]
		if len(token) <= 128 {
			for _, w := range words {
				if !strings.EqualFold(token, w.From) {
					continue
				}
				if out.Len()+start-prev+len(w.To)+len(s)-end > limit {
					return false
				}
				out.WriteString(s[prev:start])
				out.WriteString(w.To)
				prev = end
				break
			}
		}
		start = -1
		return true
	}
	if !utf8.ValidString(s) {
		return s
	}
	for k, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) || r == '_' {
			if start < 0 {
				start = k
			}
		} else if !replace(k) {
			return s
		}
	}
	if !replace(len(s)) || prev == 0 {
		return s
	}
	out.WriteString(s[prev:])
	return out.String()
}
