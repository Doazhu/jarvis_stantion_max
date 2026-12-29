package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestListenScriptChecksNextToConfig(t *testing.T) {
	script, err := filepath.Abs("../../scripts/deploy/bridge-listen.sh")
	if err != nil {
		t.Fatal(err)
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	write := func(name, data string, mode os.FileMode) string {
		p := filepath.Join(root, name)
		if e := os.MkdirAll(filepath.Dir(p), 0o700); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(p, []byte(data), mode); e != nil {
			t.Fatal(e)
		}
		return p
	}
	if runtime.GOOS == "darwin" {
		write("shim/stat", "#!/bin/sh\nexec /usr/bin/stat -f %Lp \"$3\"\n", 0o700)
		write("shim/sha256sum", "#!/bin/sh\nexec /usr/bin/shasum -a 256 \"$@\"\n", 0o700)
	}
	bin := write("bridge", "#!/bin/sh\n[ -f \"$(dirname \"$2\")/llm.json\" ] || exit 1\ngrep -q '127.0.0.1:8443' \"$2\"\n", 0o700)
	cfg := write("live/config.json", "{\n  \"listen\": \"0.0.0.0:8443\",\n  \"llm_config_file\": \"llm.json\"\n}\n", 0o600)
	run := func(out string) (string, error) {
		c := exec.Command("sh", script, "prepare", "--bin", bin, filepath.Join(root, out), cfg)
		c.Env = append(os.Environ(), "PATH="+filepath.Join(root, "shim")+":"+os.Getenv("PATH"))
		b, e := c.CombinedOutput()
		return string(b), e
	}
	if out, e := run("no-llm"); e == nil || !strings.Contains(out, "rejected candidate") {
		t.Fatalf("missing neighbour accepted: %v %s", e, out)
	}
	write("live/llm.json", "{}\n", 0o600)
	if out, e := run("ok"); e != nil || !strings.Contains(out, "check-config listen-1 rc=0") {
		t.Fatalf("relative neighbour rejected: %v %s", e, out)
	}
	left, err := filepath.Glob(filepath.Join(root, "live", ".listen-check.*"))
	if err != nil || len(left) != 0 {
		t.Fatalf("check files left: %v %v", left, err)
	}
	if b, _ := os.ReadFile(cfg); !strings.Contains(string(b), "0.0.0.0:8443") {
		t.Fatal("live config changed")
	}
}
