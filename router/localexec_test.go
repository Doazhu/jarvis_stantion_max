package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func fakeProc(t *testing.T, rows map[string]string) {
	t.Helper()
	dir := t.TempDir()
	for pid, stat := range rows {
		if err := os.MkdirAll(filepath.Join(dir, pid), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, pid, "stat"), []byte(stat), 0600); err != nil {
			t.Fatal(err)
		}
	}
	old := procDir
	procDir = dir
	t.Cleanup(func() { procDir = old })
}

func TestSpotifyProcessesWithoutShell(t *testing.T) {
	fakeProc(t, map[string]string{
		"1":    "1 (librespot) S 0 1 1",
		"40":   "40 (librespot-helper) S 1 1 1",
		"50":   "50 (librespot) S 1 50 50",
		"51":   "51 (a) b (c) S 50 50 50",
		"60":   "60 (broken",
		"70":   "70 (short) S",
		"self": "50 (librespot) S 1 50 50",
	})
	if got := spotifyState(); got != "playing" {
		t.Fatal(got)
	}
	got := spotifyTargets()
	slices.Sort(got)
	if !slices.Equal(got, []int{50, 51}) {
		t.Fatal(got)
	}
	fakeProc(t, map[string]string{"50": "50 (librespot) T 1 50 50"})
	if got := spotifyState(); got != "paused" {
		t.Fatal(got)
	}
	fakeProc(t, nil)
	if librespotAlive() || spotifyState() != "not_running" || spotifyTargets() != nil {
		t.Fatal("empty")
	}
}
