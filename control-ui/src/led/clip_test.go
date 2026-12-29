package led

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/gif"
	"slices"
	"strings"
	"testing"
)

func TestFullFrames(t *testing.T) {
	for _, n := range []int{1, 2, 300} {
		c := Clip{}
		for i := 0; i < n; i++ {
			p := make([]byte, Pixels)
			for j := range p {
				p[j] = byte((j + i) * 31)
			}
			c.Frames = append(c.Frames, base64.StdEncoding.EncodeToString(p))
			c.Delays = append(c.Delays, 2+i%12)
		}
		b, err := c.Encode()
		if err != nil {
			t.Fatal(err)
		}
		g, err := gif.DecodeAll(bytes.NewReader(b))
		if err != nil || len(g.Image) != n || g.LoopCount != -1 || !slices.Equal(c.Delays, g.Delay) {
			t.Fatal("timing", n, err)
		}
		for i, f := range g.Image {
			if f.Bounds() != image.Rect(0, 0, 25, 16) || f.Stride != 25 || g.Disposal[i] != gif.DisposalNone || len(f.Palette) != 256 || base64.StdEncoding.EncodeToString(f.Pix) != c.Frames[i] {
				t.Fatal("frame", i)
			}
			for j, p := range f.Palette {
				r, g, b, a := p.RGBA()
				if r != uint32(j)*257 || g != r || b != r || a != 65535 {
					t.Fatal("palette", i, j)
				}
			}
		}
	}
}
func TestRejectedFrames(t *testing.T) {
	row := base64.StdEncoding.EncodeToString(make([]byte, Pixels))
	for i, c := range []Clip{
		{}, {[]string{row}, nil}, {[]string{row}, []int{1}}, {[]string{row}, []int{1001}},
		{[]string{row[:533] + "B=="}, []int{50}},
		{[]string{row[:535]}, []int{100}},
		{[]string{strings.Repeat("A", 536)}, []int{50}},
		{slices.Repeat([]string{row}, 301), slices.Repeat([]int{5}, 301)},
		{slices.Repeat([]string{row}, 7), slices.Repeat([]int{1000}, 7)},
	} {
		if c.Valid() {
			t.Fatal("accepted", i)
		}
	}
}
