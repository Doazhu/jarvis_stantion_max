package main

import (
	"os"
	"strings"
	"testing"
)

const sessionLine = "  tag=spotify-android-tv-media-session, package=com.spotify.tv.android"

func TestTransport(t *testing.T) {
	all := map[int]string{nextTV: "next\nq\n", previousTV: "previous\nq\n", pauseTV: "pause\nq\n"}
	for action, want := range all {
		input, ok := monitorRequest(action, sessionLine+"\n  tag=unrelated, package=com.yandex.io.sdk")
		if !ok || input != want {
			t.Errorf("%v sent %q", action, input)
		}
		for _, bad := range []string{"", sessionLine + "\n" + sessionLine, sessionLine + "\n  tag=" + spotifyTVTag + ", package=com.yandex.io.sdk", "tag=" + spotifyTVTag + ", package=com.yandex.io.sdk", "tag=other, package=com.spotify.tv.android", sessionLine + "other"} {
			if s, ok := monitorRequest(action, bad); ok || s != "" {
				t.Fatalf("accepted unsafe %q", bad)
			}
		}
	}
	if _, ok := monitorRequest(0, sessionLine); ok {
		t.Fatal("unrecognized transport accepted")
	}
}
func TestNewAliases(t *testing.T) {
	if spotifyTVAlias.NumSubexp() != previousTV {
		t.Fatal("extra capturing group")
	}
	patterns, err := os.ReadFile("spotify.regex")
	if err != nil || string(patterns) != spotifyTVAliasPattern {
		t.Fatal("rule mismatch")
	}
	n := 0
	for action, phrases := range map[int][]string{
		nextTV:     {"дальше", "следующий", "переключи трек", "переключи трек", "пропусти", "пропусти трек", "скип", "дальше в спотифай", "spotify, следующий"},
		previousTV: {"назад", "предыдущий", "предыдущий трек", "верни трек", "Спотифай, назад"},
		0:          {"что было дальше", "что было дальше?", "кто говорит громче", "зачем ты переключи трек", "скипетр", "шаг назад", "иди дальше", "не пропусти трек", "громче", "тише", "погромче", "убавь громкость", "потише", "следующий автобус", "не верни трек", "что дальше", "кто такой диджей", "не включай музыку", "который сейчас час?", "выключи свет", "переключи трек звучит тише", "не делай громче", "проверь паузу"},
	} {
		for _, q := range phrases {
			for _, in := range []string{q, "  " + strings.ToUpper(q) + "  ", "Джарвис, " + q + "!", "Пожалуйста, " + q + "."} {
				if got := spotifyAction(in); got != action {
					t.Errorf("%q got %d want %d", in, got, action)
				}
				n++
			}
		}
	}
	t.Log(n, "new and negative phrase variants tested")
}
