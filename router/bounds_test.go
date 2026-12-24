package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBoundedAppend(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "metrics")
	for _, s := range []string{"abc", "de", "f", "ga", "123", "456"} {
		if err := boundedAppend(file, []byte(s), 5); err != nil {
			t.Fatal(err)
		}
	}
	before, e := os.ReadFile(file + ".previous")
	if e != nil || string(before) != "123" {
		t.Fatal(e)
	}
	b, e := os.ReadFile(file)
	if e != nil || string(b) != "456" {
		t.Fatal(e)
	}
	b, e = tailFile(file, 2)
	if e != nil || string(b) != "56" {
		t.Fatal(e)
	}
	if boundedAppend(file, []byte(strings.Repeat("x", 6)), 5) == nil {
		t.Fatal("oversized")
	}
	link := filepath.Join(dir, "link")
	if os.Symlink(file, link) != nil {
		t.Fatal("link setup")
	}
	if boundedAppend(link, []byte("x"), 5) == nil {
		t.Fatal("accepted link")
	}
	if _, err := tailFile(link, 5); err == nil {
		t.Fatal("read link")
	}
}
func TestMetricsWindow(t *testing.T) {
	dir := t.TempDir()
	cfg := defaults()
	cfg.DataDir = dir
	m := NewMetrics(cfg)
	m.Record(metricEntry{Kind: "local_exec", Model: "local"})
	loaded := NewMetrics(cfg)
	if len(loaded.rows) != 1 || loaded.rows[0].Kind != "local_exec" {
		t.Fatal("metrics roundtrip")
	}
}
