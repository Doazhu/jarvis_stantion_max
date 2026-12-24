package options

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestNoStaleSave(t *testing.T) {
	c, b := sample(t)
	dir := protected(t)
	if e := Save(dir, b, All); e != nil {
		t.Fatal(e)
	}
	c.Speech.Enabled = true
	newData := encode(t, c)
	if e := Save(dir, newData, All); e != nil {
		t.Fatal(e)
	}
	c.Guest.Enabled = true
	if e := save(dir, encode(t, c), All, b); e == nil {
		t.Fatal("race")
	}
	got, _ := os.ReadFile(filepath.Join(dir, Name))
	if !bytes.Equal(got, newData) {
		t.Fatal("stale edit overwrote active changes")
	}
}
