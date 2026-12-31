package led

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image"
	"image/color"
	"image/gif"
)

const (
	Width    = 25
	Height   = 16
	Pixels   = Width * Height
	MaxBytes = 164 << 10
)

type Clip struct {
	Frames []string `json:"frames"`
	Delays []int    `json:"delays"`
}

var ErrClip = errors.New("Ожидаются полные кадры 25×16 и интервалы в сотых секунды")
var palette = func() color.Palette {
	p := make(color.Palette, 256)
	for i := range p {
		p[i] = color.Gray{Y: uint8(i)}
	}
	return p
}()

func (c Clip) build() (*gif.GIF, error) {
	if len(c.Frames) < 1 || len(c.Frames) > 300 || len(c.Delays) != len(c.Frames) {
		return nil, ErrClip
	}
	g := gif.GIF{Config: image.Config{ColorModel: palette, Width: Width, Height: Height}, Delay: c.Delays, LoopCount: -1}
	total := 0
	for i, f := range c.Frames {
		delay := c.Delays[i]
		if delay < 2 || delay > 1000 || total+delay > 6000 || len(f) != base64.StdEncoding.EncodedLen(Pixels) {
			return nil, ErrClip
		}
		total += delay
		p, e := base64.StdEncoding.Strict().DecodeString(f)
		if e != nil || len(p) != Pixels {
			return nil, ErrClip
		}
		g.Image = append(g.Image, &image.Paletted{Rect: image.Rect(0, 0, Width, Height), Stride: Width, Palette: palette, Pix: p})
		g.Disposal = append(g.Disposal, gif.DisposalNone)
	}
	return &g, nil
}

func (c Clip) Valid() bool {
	_, err := c.build()
	return err == nil
}

func (c Clip) Encode() ([]byte, error) { return c.encode(-1) }

// EncodeLoop preserves the infinite repeat expected by native SDK transitions.
func (c Clip) EncodeLoop() ([]byte, error) { return c.encode(0) }

func (c Clip) encode(loop int) ([]byte, error) {
	g, err := c.build()
	if err != nil {
		return nil, err
	}
	g.LoopCount = loop
	var b bytes.Buffer
	if gif.EncodeAll(&b, g) != nil {
		return nil, ErrClip
	}
	return b.Bytes(), nil
}
