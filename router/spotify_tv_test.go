package main

import (
	"context"
	"regexp"
	"strings"
	"testing"
)

func TestAliases(t *testing.T) {
	b := regexp.MustCompile("(?i)" + spotifyTVAliasPattern)
	tests := map[int][]string{
		dj:      {"включи ди-джея", "диджея", "включи ди-джея", "Включи ди джея", "Джарвис, включи ди-джея!", "Включи DJ", "включи ди‑джея"},
		daylist: {"дневной плейлист", "Дневной плейлист"},
		blend:   {"включи синтез", "Джарвис, включи синтез!"},
		liked:   {"включи любимые треки", "любимые треки", "Включи мои любимые треки"},
		pauseTV: {"стоп", "Пауза.", "Выключи музыку", "джарвис, стоп!", "останови музыку"},
		0:       {"который сейчас час?", "кто такой диджей", "не включай музыку", "не дневной плейлист", "стоп-кран", "Как сказать стоп?", "не выключи музыку", "Какой сегодня день?", "дневной плейлист в Яндексе", "Что такое дневной плейлист?", "Джарвис, кто такой диджей?", "почему пауза", "включи синтезатор", "выключи свет", "стоп музыка потом включи", "почему ты сказал дневной плейлист", ""}}
	count := 0
	for want, phrases := range tests {
		for _, phrase := range phrases {
			for _, p := range []string{phrase, "  " + strings.ToUpper(phrase) + "  "} {
				count++
				if got := spotifyAction(p); got != want || b.MatchString(p) != (want != 0) {
					t.Errorf("%q: want=%d, got=%d", p, want, got)
				}
			}
		}
	}
	t.Logf("%d routing cases", count)
}

func TestBlendURI(t *testing.T) {
	const id = "Test1234567890Playlist"
	if blendURI(id) != "spotify:playlist:"+id {
		t.Fatal("expected a playlist URI")
	}
	for _, invalid := range []string{"", id[:21], id + "0", id + "\n", id[:21] + "_", "spotify:playlist:" + id, "YOUR_BLEND_PLAYLIST_ID"} {
		if blendURI(invalid) != "" {
			t.Fatal("invalid playlist ID accepted")
		}
	}
	// A public build must handle the intent locally without launching Android.
	if blendPlaylistID == "" {
		answer, handled := runSpotifyTVAlias(context.Background(), "включи синтез")
		if !handled || answer != "Плейлист «Синтез» в Spotify не настроен." {
			t.Fatal("missing playlist must be reported")
		}
	}
}
func TestTag(t *testing.T) {
	one := "  tag=spotify-android-tv-media-session, package=com.spotify.tv.android"
	other := "  tag=spotify-android-tv-media-session, package=org.other"
	if !uniqueTVSession("Sessions:\n" + one + "\n tag=other, package=org.other") {
		t.Fatal("valid session refused")
	}
	for _, s := range []string{"", one + ".invalid", other, one + "\n" + other, other + "\n" + one, one + "\n" + one} {
		if uniqueTVSession(s) {
			t.Fatalf("accepted ambiguous session %q", s)
		}
	}
}
