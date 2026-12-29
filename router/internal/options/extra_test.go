package options

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func withExtra(t *testing.T, extra string) []byte {
	t.Helper()
	b, e := os.ReadFile("testdata/v1.json")
	if e != nil {
		t.Fatal(e)
	}
	b = bytes.TrimSpace(b)
	return append(append(bytes.TrimSpace(b[:len(b)-1]), []byte(extra)...), '}')
}

func TestPanelKeysAreOpaque(t *testing.T) {
	for name, x := range map[string]struct {
		extra string
		ok    bool
	}{
		"absent":    {"", true},
		"both":      {`,"display":{"any":[1,{"deep":null}]},"ring":{}`, true},
		"one":       {`,"ring":{"a":1}`, true},
		"duplicate": {`,"ring":{},"ring":{}`, false},
		"array":     {`,"display":[]`, false},
		"null":      {`,"display":null`, false},
		"case":      {`,"Display":{}`, false},
		"unknown":   {`,"screen":{}`, false},
		"oversize":  {`,"display":{"a":"` + strings.Repeat("x", MaxBytes) + `"}`, false},
	} {
		if _, e := Parse(withExtra(t, x.extra), All); (e == nil) != x.ok {
			t.Errorf("%s: %v", name, e)
		}
	}
}

func TestSwitchKeepsPanelKeys(t *testing.T) {
	d := t.TempDir()
	if e := os.Chmod(d, 0700); e != nil {
		t.Fatal(e)
	}
	b := withExtra(t, `,"display":{"scene":"clock"},"ring":{"enabled":true}`)
	if e := Save(d, b, All); e != nil {
		t.Fatal(e)
	}
	s := New(d, All)
	c, e := s.Load()
	if e != nil {
		t.Fatal(e)
	}
	if e := s.Set("guest", !c.Guest.Enabled); e != nil {
		t.Fatal(e)
	}
	b, e = os.ReadFile(filepath.Join(d, Name))
	if e != nil {
		t.Fatal(e)
	}
	var m map[string]json.RawMessage
	if json.Unmarshal(b, &m) != nil || !bytes.Contains(m["display"], []byte(`"clock"`)) || !bytes.Contains(m["ring"], []byte("true")) {
		t.Fatal("panel keys lost")
	}
}
