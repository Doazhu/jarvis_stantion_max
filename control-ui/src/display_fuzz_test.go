package main

import (
	"encoding/json"
	"jarviscontrol/panel"
	"strings"
	"testing"
	"time"
	"unicode"
	"unicode/utf8"
)

func fuzzDisplayConfig() panel.Config {
	c := panel.Default("#AAFFAA", "#FFAAFF", 100, 25, "23:00", "07:00")
	c.Display.Auto = false
	return c
}

func fuzzDisplayDecode(t *testing.T, c panel.Config, slot string, raw []byte) (panel.Config, bool) {
	t.Helper()
	var m map[string]json.RawMessage
	if err := json.Unmarshal(packed(c.Display), &m); err != nil {
		t.Fatal(err)
	}
	m[slot] = raw
	b, err := json.Marshal(object{"display": m, "ring": c.Ring})
	if err != nil {
		return panel.Config{}, false
	}
	got, err := decodePanel(b)
	if err != nil {
		return panel.Config{}, false
	}
	return got, true
}

func FuzzPanelBitmap25x16(f *testing.F) {
	row := strings.Repeat("01", 12) + "0"
	rows := make([]string, 16)
	for i := range rows {
		rows[i] = row
	}
	bm := panel.Bitmap{FPS: 4, Palette: []string{"#000000", "#FFFFFF"}, Frames: [][]string{rows}}
	f.Add([]byte{}, uint8(0), true)
	f.Add([]byte{15, 24}, uint8(1), true)
	f.Add([]byte{16}, uint8(2), true)
	f.Add([]byte{25}, uint8(3), true)
	f.Add([]byte{}, uint8(4), false)
	f.Add([]byte{7}, uint8(5), true)
	f.Add([]byte(`{"fps":4,"palette":["#000000"],"frames":null}`), uint8(6), true)
	f.Fuzz(func(t *testing.T, input []byte, mode uint8, selected bool) {
		if len(input) > panelInput {
			return
		}
		c := fuzzDisplayConfig()
		if selected {
			c.Display.Scene = "custom_bitmap"
		}
		v := bm
		raw := input
		arg := uint8(0)
		if len(input) > 0 {
			arg = input[0]
		}
		switch mode % 7 {
		case 0:
			v.FPS = int(arg % 20)
		case 1:
			v.Frames = [][]string{append([]string(nil), rows...)}
			v.Frames[0][int(arg)%16] = string(input)
		case 2:
			v.Frames = [][]string{rows[:int(arg)%17]}
		case 3:
			v.Frames = make([][]string, int(arg)%6)
			for i := range v.Frames {
				v.Frames[i] = rows
			}
		case 4:
			v.Frames = [][]string{}
		case 5:
			v.Palette = []string{"#000000", string(input)}
		}
		if mode%7 != 6 {
			raw = packed(v)
		}
		got, ok := fuzzDisplayDecode(t, c, "custom_bitmap", raw)
		if !ok {
			return
		}
		b := got.Display.Bitmap
		if b.FPS < 1 || b.FPS > 10 || len(b.Palette) < 1 || len(b.Palette) > 16 || b.Frames == nil || len(b.Frames) > 4 || (selected && len(b.Frames) == 0) {
			t.Fatal("accepted dimensions outside display contract")
		}
		for _, frame := range b.Frames {
			if len(frame) != 16 {
				t.Fatal("accepted invalid height")
			}
			for _, row := range frame {
				if len(row) != 25 || strings.ContainsAny(row, "0123456789abcdef"[len(b.Palette):]) || strings.Trim(row, "0123456789abcdef") != "" {
					t.Fatal("accepted invalid row or palette index")
				}
			}
		}
		f := panel.Render(got, panel.Input{At: time.Unix(0, 0)})
		if selected && (f.Scene != "custom_bitmap" || f.Data != "ok") {
			t.Fatal("accepted bitmap cannot be rendered")
		}
	})
}

func FuzzTicker(f *testing.F) {
	for _, text := range []string{"Тест +25°C", strings.Repeat("Я", 80), strings.Repeat("Я", 81), "", "строка\nвторая", "<тег>", "е\u0301"} {
		f.Add(packed(panel.Ticker{Fields: []string{"model", "tts"}, Text: text, Color: "#70F080", Speed: 5}))
	}
	f.Add([]byte(`{"fields":["tts","tts"],"text":"Тест","color":"#FFFFFF","speed_px_s":2}`))
	f.Fuzz(func(t *testing.T, raw []byte) {
		if len(raw) > panelInput {
			return
		}
		c := fuzzDisplayConfig()
		c.Display.Scene = "ticker"
		got, ok := fuzzDisplayDecode(t, c, "ticker", raw)
		if !ok {
			return
		}
		v := got.Display.Ticker
		if v.Fields == nil || len(v.Fields) > 3 || v.Speed < 2 || v.Speed > 20 || utf8.RuneCountInString(v.Text) > 80 {
			t.Fatal("accepted ticker outside display contract")
		}
		seen := map[string]bool{}
		for _, field := range v.Fields {
			if seen[field] || (field != "model" && field != "tts" && field != "spotify") {
				t.Fatal("accepted duplicate or unknown ticker field")
			}
			seen[field] = true
		}
		if strings.ContainsFunc(v.Text, func(r rune) bool {
			return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune(" .,:!?+-%°·", r)
		}) {
			t.Fatal("accepted forbidden ticker character")
		}
		f := panel.Render(got, panel.Input{At: time.Unix(45, 0)})
		if len(f.Screen) != 25*16*3 {
			t.Fatal("rendered ticker has wrong dimensions")
		}
	})
}
