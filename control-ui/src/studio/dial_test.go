package studio

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"slices"
	"testing"
	"time"
)

func sampleDial() Dial {
	return Dial{Clock: Clock{Font: "large", Hours: 24, Colon: "breathe"}, Widgets: []string{"date", "weekday", "temp"}, RotateS: 5, Text: Text{Speed: 45}, Screen: Screen{Brightness: 90, NightMax: 15, Schedule: Schedule{true, "23:00", "07:00"}}}
}

var localZone = time.FixedZone("MSK", 3*3600)

// Golden frames shared with drawFace in qa/studio-screen.mjs, including
// Cyrillic glyphs, degrees, spacing and transfer to the LED palette.
func TestDialPreviewParity(t *testing.T) {
	d := sampleDial()
	now := time.Date(2026, 12, 30, 14, 39, 0, 0, localZone)
	temp := 1.6
	in := DialInput{Temperature: &temp, Expires: now.Add(time.Hour)}
	for sec, want := range map[int]string{1: "c42beefaab13720088", 6: "78b4a5725503c1a67e", 11: "f9e77a64c9313e2045", 61: "3ec2c10557adcfe2d3"} {
		p := d.Frame(now.Add(time.Duration(sec)*time.Second), in)
		if got := fmt.Sprintf("%x", sha256.Sum256(p[:])); got[:len(want)] != want {
			t.Errorf("second %d: %s != %s", sec, got[:len(want)], want)
		}
	}
}

func TestDialMidnightAndNightCap(t *testing.T) {
	d := sampleDial()
	d.Widgets = []string{"date"}
	at := time.Date(2026, 12, 31, 23, 59, 59, 0, localZone)
	before, after := d.Frame(at, DialInput{}), d.Frame(at.Add(time.Second), DialInput{})
	cut := 11 * Width
	if bytes.Equal(before[:cut], after[:cut]) || bytes.Equal(before[cut:], after[cut:]) {
		t.Fatal("clock or date froze")
	}
	for _, tc := range []struct {
		hr, min int
		peak    byte
	}{{22, 59, 218}, {23, 0, 15}, {6, 59, 15}, {7, 0, 218}} {
		p := d.Frame(time.Date(2026, 12, 30, tc.hr, tc.min, 0, 0, localZone), DialInput{})
		if slices.Max(p[:]) != tc.peak {
			t.Errorf("brightness at %d:%d", tc.hr, tc.min)
		}
	}
}

func TestDialWidgetsAndLayouts(t *testing.T) {
	d := sampleDial()
	at := time.Date(2026, 12, 30, 1, 3, 14, 0, localZone)
	z := 0.
	in := DialInput{Temperature: &z, Expires: at.Add(time.Second), Status: "Жду", Track: "A", TimerEnd: at.Add(65 * time.Second)}
	if d.widget("temp", at, in, 25) != "0°" || d.widget("temp", in.Expires, in, 25) != "--°" || d.widget("temp", at, DialInput{}, 25) != "--°" {
		t.Fatal("real zero and missing data must differ")
	}
	if d.widget("timer", at, in, 25) != "1:05" || d.widget("timer", in.TimerEnd, in, 25) != "" {
		t.Fatal("timer")
	}
	for _, font := range []string{"compact", "3x5", "4x6", "large"} {
		for _, hours := range []int{12, 24} {
			d.Clock = Clock{font, hours, "blink"}
			d.Text.Value = "Привет"
			d.Widgets = Widgets
			if err := d.Validate(); err != nil {
				t.Fatal(err)
			}
			for sec := range 70 {
				p := d.Frame(at.Add(time.Duration(sec)*time.Second), in)
				if slices.Max(p[:]) == 0 {
					t.Fatal(font, hours, sec)
				}
			}
			d.Widgets = []string{}
			before, after := d.Frame(at, in), d.Frame(at.Add(600*time.Millisecond), in)
			if before == after {
				t.Fatal("colon not moving", font)
			}
			d.Clock.Colon = "steady"
			if d.Frame(at, in) != d.Frame(at.Add(time.Second), in) {
				t.Fatal("unexpected animation")
			}
		}
	}
}
