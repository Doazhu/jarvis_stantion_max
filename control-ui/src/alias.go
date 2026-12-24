package main

import (
	"regexp"
	"strings"
)

const sep = `[\s\p{Z},.:;!?…—–]`
const thinkStart = `^[\s\p{Z}]*(?:джарвис` + sep + `+)?`
const ThinkPrefix = thinkStart + `(?:подумай|поразмышляй|спроси[\s\p{Z}]+и[\s.\-]*и)(?:(?:` + sep + `|-\s)+|$)`

var Think = regexp.MustCompile("(?i)" + ThinkPrefix)

func StripThink(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if a := Think.FindStringIndex(s); a != nil {
		return strings.TrimSpace(s[a[1]:]), true
	}
	return s, false
}

const spotifyTVAliasPattern = `^\s*(?:джарвис[,\s.!?:;]+)?(?:пожалуйста[,\s.!?:;]+)?(?:((?:включи\s+)?(?:ди[- ‐‑–]?джея|(?:ai\s+)?dj))|(включи\s+(?:музыку|spotify|спотифай)|дневной\s+плейлист)|(включи\s+(?:мои\s+)?(?:понравившиеся|любимые|избранные)(?:\s+(?:треки|песни))?|любимые\s+треки)|(включи\s+синтез(?:\s+(?:userone|юзерван)\s+(?:и\s+)?(?:usertwo|юзерту))?)|(стоп(?:\s+(?:музыку|spotify|спотифай))?|пауза|поставь\s+на\s+паузу|приостанови|(?:останови|выключи)\s+(?:музыку|spotify|спотифай))|(?:(?:spotify|спотифай)[,\s:-]+)?(?:(дальше|следующий(?:\s+трек)?|переключи\s+трек|пропусти(?:\s+трек)?|скип)|(назад|предыдущий(?:\s+трек)?|верни\s+трек))(?:\s+(?:в\s+)?(?:spotify|спотифа[йея]))?)[,\s.!?:;]*$`

var spotifyTVAlias = regexp.MustCompile(`(?i)` + spotifyTVAliasPattern)

const (
	dj = iota + 1
	daylist
	liked
	blend
	pauseTV
	nextTV
	previousTV
)

func spotifyAction(text string) int {
	groups := spotifyTVAlias.FindStringSubmatch(text)
	for i, group := range groups {
		if i > 0 && group != "" {
			return i
		}
	}
	return 0
}
