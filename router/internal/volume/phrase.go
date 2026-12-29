package volume

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

type Kind int

const (
	None Kind = iota
	Set
	Shift
	Fade
	Ask
)

type Command struct {
	Kind   Kind
	Value  int
	Length time.Duration
}

const RulePattern = `^\s*(?:(?:алиса|джарвис)[,\s.!?:;]+)?(?:пожалуйста[,\s.!?:;]+)?(?:(?:какая|какой)\s+(?:сейчас\s+)?(?:громкость|уровень\s+громкости)|(?:(?:сделай|поставь|установи|выставь|включи)\s+)?(?:громкость|звук)\s+(?:на\s+|до\s+)?(?:\d{1,3}|[а-яё]+(?:\s+[а-яё]+)?)\s*(?:%|процент[а-я]*)?|(?:(?:сделай|сделать)\s+)?(?:по)?(?:тише|громче)(?:\s+на\s+(?:\d{1,3}|[а-яё]+(?:\s+[а-яё]+)?)\s*(?:%|процент[а-я]*)?)?|(?:прибавь|убавь|добавь|увеличь|уменьши)(?:\s+(?:громкость|звук|музыку))?(?:\s+на\s+(?:\d{1,3}|[а-яё]+(?:\s+[а-яё]+)?)\s*(?:%|процент[а-я]*)?)?|(?:плавно\s+(?:выключи|заглуши|останови|убери)\s+(?:музыку|звук)(?:\s+за\s+[\dа-яё\s]+)?|(?:выключи|заглуши|останови|убери)\s+(?:музыку|звук)\s+(?:плавно(?:\s+за\s+[\dа-яё\s]+)?|за\s+[\dа-яё\s]+)))[,\s.!?:;]*$`

var (
	wake     = regexp.MustCompile(`^(?:алиса|джарвис)\s+`)
	junk     = regexp.MustCompile(`[^а-я0-9%]+`)
	ask      = regexp.MustCompile(`^(?:какая|какой) (?:сейчас )?(?:громкость|уровень громкости)$`)
	set      = regexp.MustCompile(`^(?:(?:сделай|поставь|установи|выставь|включи) )?(?:громкость|звук) (?:на |до )?(.+)$`)
	shift    = regexp.MustCompile(`^(?:(?:сделай|сделать) )?(?:по)?(тише|громче)(?: на (.+))?$`)
	change   = regexp.MustCompile(`^(прибавь|добавь|увеличь|убавь|уменьши)(?: (громкость|звук|музыку))?(?: на (.+))?$`)
	fade     = regexp.MustCompile(`^(?:(плавно) )?(?:выключи|заглуши|останови|убери) (?:музыку|звук)(?: (плавно))?(?: за (.+))?$`)
	percents = regexp.MustCompile(` ?(?:%|процент[а-я]*)$`)
)

var units = map[string]int{"ноль": 0, "один": 1, "одну": 1, "одна": 1, "два": 2, "две": 2, "три": 3, "четыре": 4, "пять": 5, "шесть": 6, "семь": 7, "восемь": 8, "девять": 9,
	"десять": 10, "одиннадцать": 11, "двенадцать": 12, "тринадцать": 13, "четырнадцать": 14, "пятнадцать": 15, "шестнадцать": 16, "семнадцать": 17, "восемнадцать": 18, "девятнадцать": 19}
var tens = map[string]int{"двадцать": 20, "тридцать": 30, "сорок": 40, "пятьдесят": 50, "шестьдесят": 60, "семьдесят": 70, "восемьдесят": 80, "девяносто": 90}

func number(s string) (int, bool) {
	if n, err := strconv.Atoi(s); err == nil {
		return n, n >= 0 && n <= 9999
	}
	if s == "сто" {
		return 100, true
	}
	if n, ok := units[s]; ok {
		return n, true
	}
	a, b, pair := strings.Cut(s, " ")
	n, ok := tens[a]
	if !ok || !pair {
		return n, ok
	}
	m, ok := units[b]
	return n + m, ok && m > 0 && m < 10
}

func amount(s string, alice bool) (int, bool) {
	bare := percents.ReplaceAllString(s, "")
	n, ok := number(bare)
	if ok && alice && bare == s && n <= 10 {
		n *= 10
	}
	return n, ok && n <= Max
}

func length(s string) (time.Duration, bool) {
	switch s {
	case "минуту", "одну минуту":
		return time.Minute, true
	case "полминуты":
		return 30 * time.Second, true
	case "полчаса":
		return 30 * time.Minute, true
	case "час":
		return time.Hour, true
	}
	at := strings.LastIndexByte(s, ' ')
	if at < 0 {
		return 0, false
	}
	n, ok := number(s[:at])
	unit := time.Second
	switch word := s[at+1:]; {
	case strings.HasPrefix(word, "минут"):
		unit = time.Minute
	case !strings.HasPrefix(word, "секунд"):
		return 0, false
	}
	d := time.Duration(n) * unit
	return d, ok && d >= time.Second && d <= time.Hour
}

func Understand(text string, c Config) Command {
	s := strings.TrimSpace(junk.ReplaceAllString(strings.ReplaceAll(strings.ToLower(text), "ё", "е"), " "))
	s = strings.TrimPrefix(wake.ReplaceAllString(s, ""), "пожалуйста ")
	s = strings.TrimSuffix(s, " пожалуйста")
	if ask.MatchString(s) {
		return Command{Kind: Ask}
	}
	if m := set.FindStringSubmatch(s); m != nil {
		switch m[1] {
		case "максимум", "полную", "всю":
			return Command{Kind: Set, Value: Max}
		case "минимум":
			return Command{Kind: Set, Value: 1}
		}
		if n, ok := amount(m[1], c.Tens); ok {
			return Command{Kind: Set, Value: n}
		}
		return Command{}
	}
	word, by := "", ""
	if m := shift.FindStringSubmatch(s); m != nil {
		word, by = m[1], m[2]
	} else if m := change.FindStringSubmatch(s); m != nil {
		word, by = m[1], m[3]
		if by == "" && (m[2] == "музыку" || m[2] == "" && word != "прибавь" && word != "убавь") {
			return Command{}
		}
	}
	if word != "" {
		n, ok := c.Nudge, true
		if by != "" {
			n, ok = amount(by, c.Tens)
		}
		if !ok || n == 0 {
			return Command{}
		}
		if word == "тише" || word == "убавь" || word == "уменьши" {
			n = -n
		}
		return Command{Kind: Shift, Value: n}
	}
	if m := fade.FindStringSubmatch(s); m != nil && (m[1]+m[2]+m[3] != "") {
		d := time.Duration(c.SleepS) * time.Second
		if m[3] != "" {
			var ok bool
			if d, ok = length(m[3]); !ok {
				return Command{}
			}
		}
		return Command{Kind: Fade, Length: d}
	}
	return Command{}
}
