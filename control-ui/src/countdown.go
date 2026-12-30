package main

import (
	"encoding/base64"
	"fmt"
	"jarviscontrol/led"
	"time"
)

var clockDigits = [10][5]byte{
	{15, 9, 9, 9, 15}, {2, 6, 2, 2, 7}, {15, 1, 15, 8, 15}, {15, 1, 7, 1, 15}, {9, 9, 15, 1, 1},
	{15, 8, 15, 1, 15}, {15, 8, 15, 9, 15}, {15, 1, 2, 4, 4}, {15, 9, 15, 9, 15}, {15, 9, 15, 1, 15},
}

func clockText(left int) string {
	if left >= 6000 {
		return fmt.Sprintf("%02d:%02d", min(left/3600, 99), left/60%60)
	}
	return fmt.Sprintf("%02d:%02d", left/60%100, left%60)
}

func countdown(base led.Clip, left int) ([]byte, error) {
	var out led.Clip
	duration := 0
	for _, delay := range base.Delays {
		duration += delay
	}
	if duration < 1 {
		return nil, led.ErrClip
	}
	for j := 0; j < min(30, left+1); j++ {
		for part := 0; part < 2; part++ {
			offset := (j*100 + part*50) % duration
			index := 0
			for offset >= base.Delays[index] {
				offset -= base.Delays[index]
				index++
			}
			pixels, err := base64.StdEncoding.DecodeString(base.Frames[index])
			if err != nil || len(pixels) != led.Pixels {
				return nil, led.ErrClip
			}
			var bright byte
			for _, v := range pixels {
				bright = max(bright, v)
			}
			clear(pixels[9*25:])
			for i, c := range clockText(left - j) {
				if c == ':' {
					pixels[11*25+12] = bright
					pixels[13*25+12] = bright
					continue
				}
				x := []int{1, 6, 0, 15, 20}[i]
				for y, row := range clockDigits[c-'0'] {
					for k := 0; k < 4; k++ {
						if row&(8>>k) != 0 {
							pixels[(10+y)*25+x+k] = bright
						}
					}
				}
			}
			if left-j >= 6000 {
				pixels[15*25+24] = bright
			}
			out.Frames = append(out.Frames, base64.StdEncoding.EncodeToString(pixels))
			out.Delays = append(out.Delays, 50)
		}
	}
	return out.Encode()
}

type change struct {
	At          int64  `json:"at"`
	Scene       string `json:"scene"`
	Fetched     bool   `json:"fetched"`
	MatrixMatch *bool  `json:"matrix_match,omitempty"`
	FollowUp    bool   `json:"follow_up,omitempty"`
}

func (s *studioOutput) record(state string) {
	s.history = append(s.history, change{At: time.Now().UnixMilli(), Scene: state})
	if len(s.history) > 12 {
		s.history = s.history[1:]
	}
}
func (s *studioOutput) markFetched() {
	if (s.auto != nil || s.clock != nil && s.clock.program != nil) && s.current != nil && s.current.fetched() && len(s.history) > 0 {
		s.history[len(s.history)-1].Fetched = true
	}
}
