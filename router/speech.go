package main

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	// Tolerant only when *rejecting* a malformed control message. A reason
	// must not be read out even if it is wrapped in Markdown or truncated.
	unsafeADV        = regexp.MustCompile("(?i)\\[[\\s\\p{Z}*_\x60]*a[\\s\\p{Z}*_\x60]*d[\\s\\p{Z}*_\x60]*v")
	okTag            = regexp.MustCompile(`(?i)\[\s*ok\s*\]`)
	codeBlocks       = regexp.MustCompile("(?s)\x60{3,}.*?(?:\x60{3,}|$)|~~~.*?(?:~~~|$)")
	mdLink           = regexp.MustCompile(`!?\[([^\]\n]*)\]\((?:[^()\n]|\([^()\n]*\))*\)`)
	webLink          = regexp.MustCompile(`(?i)<?(?:https?://|www\.)[^\s<>]+>?`)
	lineStart        = regexp.MustCompile(`(?m)^[\t ]*(?:(?:#{1,6}|>+|[-+*•▪◦]|\d{1,3}[.)])[\t ]+)+`)
	action           = regexp.MustCompile(`(?i)(?:\*{1,3}|_{1,2})\s*(?:(?:тихо|шумно|тяжело|тихонько|громко|сухо|иронично|нервно|слегка|задумчиво|демонстративно|ехидно)\s+)?(?:вздыха(?:ет|ю)|выдыха(?:ет|ю)|сме[её](?:тся|сь)|смеюсь|усмеха(?:ется|юсь)|улыба(?:ется|юсь)|хмыка(?:ет|ю)|хихика(?:ет|ю)|кашля(?:ет|ю)|кива(?:ет|ю)|подмигива(?:ет|ю)|закатывает глаза|смешок|вздох|пауза|смех)(?:\s+[^*_\n]{1,40})?\s*(?:\*{1,3}|_{1,2})`)
	emoji            = regexp.MustCompile(`[\x{1F000}-\x{1FAFF}\x{2600}-\x{27BF}\x{2300}-\x{23FF}\x{2B05}-\x{2B07}\x{2B50}\x{2B55}\x{2194}-\x{2199}\x{FE0E}\x{FE0F}\x{20E3}\x{E0020}-\x{E007F}]+`)
	spaceBeforePunct = regexp.MustCompile(` +([,.;:!?…»)])`)
	spaceAfterOpen   = regexp.MustCompile(`([«(]) +`)
	product          = regexp.MustCompile(`([0-9])[\t ]*\*[\t ]*([0-9])`)
	sensitiveRE      = regexp.MustCompile(`(?i)(?:(?:basic|bearer)\s+\S+|pza[_-][a-zA-Z0-9._-]{10,}|(?:api[_ -]?key|authorization|access[_ -]?token|refresh[_ -]?token)\s*[:=]|sk-[a-zA-Z0-9_-]{12,})`)
)

func cleanControls(raw string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Cf, r) {
			return -1
		}
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return ' '
		}
		return r
	}, raw))
}

func sanitizeVoice(s string) string {
	if !utf8.ValidString(s) || strings.ContainsRune(s, utf8.RuneError) {
		return ""
	}
	s = cleanControls(s)
	if unsafeADV.MatchString(s) || sensitiveRE.MatchString(s) {
		return ""
	}
	s = codeBlocks.ReplaceAllString(s, " ")
	s = okTag.ReplaceAllString(s, "")
	s = mdLink.ReplaceAllString(s, "$1")
	hadLink := webLink.MatchString(s)
	if hadLink {
		s = webLink.ReplaceAllStringFunc(s, func(url string) string {
			return url[len(strings.TrimRight(url, ".,;!?…")):]
		})
	}
	s = action.ReplaceAllString(s, " ")
	s = lineStart.ReplaceAllString(s, "")
	s = emoji.ReplaceAllString(s, " ")
	s = product.ReplaceAllString(s, "$1 умножить на $2")
	s = strings.NewReplacer("\x60", "", "*", "", "__", "", "_", " ", "~~", "").Replace(s)
	s = strings.Join(strings.Fields(s), " ")
	if hadLink {
		s = strings.ReplaceAll(s, ". .", ".")
	}
	s = spaceBeforePunct.ReplaceAllString(s, "$1")
	s = spaceAfterOpen.ReplaceAllString(s, "$1")
	if unsafeADV.MatchString(s) || sensitiveRE.MatchString(s) || strings.IndexFunc(s, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) < 0 {
		return ""
	}
	return s
}
