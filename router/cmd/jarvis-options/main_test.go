package main

import (
	"bytes"
	"encoding/json"
	"jarvis-router/internal/options"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOneShot(t *testing.T) {
	b, e := os.ReadFile("../../internal/options/testdata/v1.json")
	if e != nil {
		t.Fatal(e)
	}
	dir := t.TempDir()
	if e = os.Chmod(dir, 0700); e != nil {
		t.Fatal(e)
	}
	run := func(op string, b []byte, ok bool) string {
		t.Helper()
		var buf bytes.Buffer
		e := execute([]string{op}, dir, bytes.NewReader(b), &buf, options.Green)
		if (e == nil) != ok {
			t.Fatalf("unexpected result for %s", op)
		}
		if ok && !json.Valid(buf.Bytes()) {
			t.Fatal("invalid metadata")
		}
		for _, s := range []string{"Я на связи", "проверка связи", "Спотифай", "Пайпер", "private"} {
			if strings.Contains(buf.String(), s) {
				t.Fatal("content leaked")
			}
		}
		return buf.String()
	}
	run("validate", b, true)
	if _, e = os.Stat(filepath.Join(dir, options.Name)); !os.IsNotExist(e) {
		t.Fatal("validate wrote to disk")
	}
	run("save", b, true)
	if !strings.Contains(run("status", nil, true), `"scope":"green"`) {
		t.Fatal("scope")
	}
	if !strings.Contains(run("preview", nil, true), `"hardware_write":false`) {
		t.Fatal("hardware boundary")
	}
	run("save", []byte(`{"guest":{"enabled":true}}`), false)
	run("save", bytes.Repeat(b, 100), false)
	run("private", nil, false)
	c, _ := options.Parse(b, options.Green)
	c.Status.Enabled = false
	c.Preview.Enabled = false
	data, _ := json.Marshal(c)
	run("save", data, true)
	if strings.Contains(run("status", nil, true), "pids") || strings.Contains(run("preview", nil, true), "ring_color") {
		t.Fatal("disabled flags")
	}
	c.Guest.Enabled = true
	data, _ = json.Marshal(c)
	run("save", data, false)
	got, _ := os.ReadFile(filepath.Join(dir, options.Name))
	if bytes.Equal(got, data) {
		t.Fatal("unapproved write")
	}
}
