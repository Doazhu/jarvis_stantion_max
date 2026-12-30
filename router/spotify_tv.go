package main

import (
	"context"
	"jarvis-router/internal/tvctl"
	"jarvis-router/internal/volume"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

const spotifyTVPackage = "com.spotify.tv.android"
const spotifyTVTag = "spotify-android-tv-media-session"

// Set only for a private build. Keep the playlist out of the public rules.
var blendPlaylistID string
var playlistIDPattern = regexp.MustCompile(`^[A-Za-z0-9]{22}$`)

func blendURI(id string) string {
	if !playlistIDPattern.MatchString(id) {
		return ""
	}
	return "spotify:playlist:" + id
}

// This exact pattern is also installed in Quasar rule 0, which adds (?i).
// One capture per action. Never dispatch a partial match or default to a playlist.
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

// Android 9 addresses the controller by tag. Fail closed if another package
// owns the same tag or if there is no unique Spotify session.
func uniqueTVSession(list string) bool {
	found := false
	for line := range strings.SplitSeq(list, "\n") {
		line = strings.TrimSpace(line)
		key, _, _ := strings.Cut(line, ",")
		if key != "tag="+spotifyTVTag {
			continue
		}
		if found || line != "tag="+spotifyTVTag+", package="+spotifyTVPackage {
			return false
		}
		found = true
	}
	return found
}

// media monitor sends each operation to the controller selected by tag.
// Never use a global media key, even if the Spotify controller disappears.
func monitorRequest(action int, sessions string) (string, bool) {
	if !uniqueTVSession(sessions) {
		return "", false
	}
	switch action {
	case pauseTV:
		return "pause\nq\n", true
	case nextTV:
		return "next\nq\n", true
	case previousTV:
		return "previous\nq\n", true
	}
	return "", false
}

// Keep only the Android runtime warm. Session ownership is checked on every
// request. After a write, an uncertain response must never replay the action.
var tvControl = tvctl.New()

func controlSpotifyTV(ctx context.Context, action int) string {
	var verb string
	switch action {
	case pauseTV:
		verb = "pause"
	case nextTV:
		verb = "next"
	case previousTV:
		verb = "previous"
	default:
		return "Нет однозначной сессии Spotify."
	}
	result := tvControl.Do(ctx, verb)
	switch result.Status {
	case tvctl.Sent:
		return transportReply(action)
	case tvctl.Rejected:
		return "Нет однозначной сессии Spotify."
	case tvctl.NotStarted:
		if ctx.Err() == nil {
			return legacyTVControl(ctx, action)
		}
	}
	return "Не удалось передать команду в Spotify."
}

func legacyTVControl(ctx context.Context, action int) string {
	sessions, err := exec.CommandContext(ctx, "/system/bin/media", "list-sessions").Output()
	input, ok := monitorRequest(action, string(sessions))
	if err != nil || !ok {
		return "Нет однозначной сессии Spotify."
	}
	cmd := exec.CommandContext(ctx, "/system/bin/media", "monitor", spotifyTVTag)
	cmd.Stdin = strings.NewReader(input)
	out, err := cmd.CombinedOutput()
	if err != nil || strings.Contains(string(out), "No session found") ||
		strings.Contains(string(out), "Invalid command") || strings.Contains(string(out), "Error") {
		return "Не удалось передать команду в Spotify."
	}
	return transportReply(action)
}
func transportReply(action int) string {
	switch action {
	case nextTV:
		return "Переключаю трек."
	case previousTV:
		return "Предыдущий трек."
	}
	return "Отправил паузу в Spotify."
}

func openSpotifyTV(ctx context.Context, uri, reply string) string {
	_ = exec.CommandContext(ctx, "/system/bin/input", "keyevent", "KEYCODE_WAKEUP").Run()
	out, err := exec.CommandContext(ctx, "/system/bin/am", "start", "-W", "-a",
		"android.intent.action.VIEW", "-d", uri, "-p", spotifyTVPackage).CombinedOutput()
	if err != nil || !strings.Contains(string(out), "Status: ok") {
		return "Не удалось открыть Spotify на Станции."
	}
	go tvControl.Warm()
	return reply
}

func runSpotifyTVAlias(ctx context.Context, text string) (string, bool) {
	action := spotifyAction(text)
	if action == 0 {
		return "", false
	}
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	switch action {
	case dj:
		return openSpotifyTV(ctx, "spotify:playlist:37i9dQZF1EYkqdzj48dyYq", "Открываю DJ в Spotify."), true
	case daylist:
		return openSpotifyTV(ctx, "spotify:playlist:37i9dQZF1EP6YuccBxUcC1", "Открываю твой daylist в Spotify."), true
	case liked:
		return openSpotifyTV(ctx, "spotify:collection:tracks", "Открываю любимые треки в Spotify."), true
	case blend:
		uri := blendURI(blendPlaylistID)
		if uri == "" {
			return "Плейлист «Синтез» в Spotify не настроен.", true
		}
		return openSpotifyTV(ctx, uri, "Открываю ваш Синтез в Spotify."), true
	case pauseTV, nextTV, previousTV:
		edge := volume.Skipping
		if action == pauseTV {
			edge = volume.Pausing
		}
		return smooth.Around(ctx, edge, func() string { return controlSpotifyTV(ctx, action) }), true
	}
	return "", false
}
