package panel

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

func TestWebGlyphs(t *testing.T) {
	src, err := os.ReadFile("../web/glyphs.js")
	if err != nil {
		t.Fatal(err)
	}
	code := func(s sprite) string {
		var b strings.Builder
		b.WriteByte(byte('0' + s.width()))
		for _, row := range s {
			v := 0
			for _, c := range row {
				v *= 2
				if c == '#' {
					v++
				}
			}
			b.WriteByte(byte('0' + v))
		}
		return b.String()
	}
	table := func(name string) map[string]string {
		m := regexp.MustCompile(`const ` + name + `='([^']+)'`).FindSubmatch(src)
		if m == nil {
			t.Fatal(name)
		}
		out := map[string]string{}
		for x := range strings.FieldsSeq(string(m[1])) {
			r := []rune(x)
			key := string(r[0])
			if key == "_" {
				key = " "
			}
			out[key] = string(r[1:])
		}
		return out
	}
	small := table("SMALL")
	same := []rune(string(regexp.MustCompile(`const SAME='([^']+)'`).FindSubmatch(src)[1]))
	for i := 0; i < len(same); i += 2 {
		small[string(same[i])] = small[string(same[i+1])]
	}
	if len(small) != len(glyphs) {
		t.Fatal(len(small), len(glyphs))
	}
	for r, s := range glyphs {
		if small[string(r)] != code(s) {
			t.Errorf("%q %s %s", r, small[string(r)], code(s))
		}
	}
	tall := table("TALL")
	for i, s := range digits {
		if key := string(rune('0' + i)); tall[key] != code(s) {
			t.Error(key, tall[key], code(s))
		}
	}
	large := table("LARGE")
	for i, s := range largeDigits {
		if key := string(rune('0' + i)); large[key] != code(s) {
			t.Error(key, large[key], code(s))
		}
	}
}
