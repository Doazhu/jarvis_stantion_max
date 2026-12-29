package main

import (
	"bytes"
	"debug/elf"
	"encoding/binary"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func linked(t *testing.T, b []byte, s string) bool {
	f, e := elf.NewFile(bytes.NewReader(b))
	mustOK(t, e)
	for _, p := range f.Progs {
		if p.Type != elf.PT_LOAD {
			continue
		}
		part := b[p.Off : p.Off+p.Filesz]
		for at := 0; ; at++ {
			i := bytes.Index(part[at:], []byte(s))
			if i < 0 {
				break
			}
			at += i
			head := binary.LittleEndian.AppendUint64(nil, p.Vaddr+uint64(at))
			if bytes.Contains(b, binary.LittleEndian.AppendUint64(head, uint64(len(s)))) {
				return true
			}
		}
	}
	return false
}
func TestBuildScript(t *testing.T) {
	for _, tool := range []string{"bash", "shasum"} {
		if _, e := exec.LookPath(tool); e != nil {
			t.Skip("нет " + tool)
		}
	}
	d := dirTest(t)
	sums := map[string]string{}
	for _, name := range []string{"router", "router-old", "bridge", "bridge-old", "jar"} {
		mustOK(t, os.WriteFile(d+"/"+name, []byte("test "+name), 0600))
		sums[name] = sum([]byte("test " + name))
	}
	build := func(out string, extra ...string) ([]byte, string) {
		t.Helper()
		c := exec.Command("bash", "../build.sh")
		c.Env = append(os.Environ(), "JARVIS_STATION_IP="+"10."+"0.0.1", "ROUTER_BIN="+d+"/router", "VOICECHECK_JAR="+d+"/jar", "JARVIS_PANEL_OUT="+d+"/"+out,
			"ROUTER_BIN_PREVIOUS=", "BRIDGE_BIN=", "BRIDGE_BIN_PREVIOUS=", "JARVIS_BRIDGE_DIR=", "JARVIS_PIPER_DIR=", "JARVIS_BLEND_COMMAND=")
		c.Env = append(c.Env, extra...)
		msg, e := c.CombinedOutput()
		if e != nil {
			return nil, string(msg)
		}
		b, e := os.ReadFile(d + "/" + out)
		mustOK(t, e)
		return b, string(msg)
	}
	has := func(b []byte, want bool, list ...string) {
		t.Helper()
		for _, s := range list {
			if linked(t, b, s) != want {
				t.Fatalf("%q в бинарнике: %v", s, !want)
			}
		}
	}
	bridge, piper := "/data/local/bridge-test.Ab12", home+"/.jarvis-piper.Cd34"
	b, msg := build("plain")
	if b == nil {
		t.Fatal(msg)
	}
	has(b, true, qbDir, piperDir, qbHash, sums["router"], sums["jar"])
	has(b, false, bridge, piper, sums["bridge"], sums["bridge-old"], sums["router-old"])
	b, msg = build("custom", "JARVIS_BRIDGE_DIR="+bridge+"/", "JARVIS_PIPER_DIR="+piper, "BRIDGE_BIN="+d+"/bridge", "BRIDGE_BIN_PREVIOUS="+d+"/bridge-old", "ROUTER_BIN_PREVIOUS="+d+"/router-old")
	if b == nil {
		t.Fatal(msg)
	}
	has(b, true, bridge, piper, sums["bridge"], sums["bridge-old"], sums["router"], sums["router-old"])
	has(b, false, qbDir, piperDir, qbHash)
	for _, bad := range []string{"data/local/x", "/data/../x", "/data/local/x y", "/data/$(id)", "/data/x;id", "/data//x", "/"} {
		for _, name := range []string{"JARVIS_BRIDGE_DIR", "JARVIS_PIPER_DIR"} {
			b, msg := build("bad", name+"="+bad)
			expect(t, b == nil && strings.Contains(msg, name) && !strings.Contains(msg, "uid="))
		}
	}
	for _, name := range []string{"BRIDGE_BIN", "BRIDGE_BIN_PREVIOUS", "ROUTER_BIN", "ROUTER_BIN_PREVIOUS"} {
		b, msg := build("bad", name+"="+d+"/none")
		expect(t, b == nil && strings.Contains(msg, "Нет файла"))
	}
	_, e := os.Stat(d + "/bad")
	expect(t, os.IsNotExist(e))
}
