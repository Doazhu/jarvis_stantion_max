package volume

import "math"

const (
	Max   = 100
	floor = -53.75
)

type point struct {
	index int
	db    float64
}

var station = []point{{1, -53.75}, {10, -52.87}, {20, -43.17}, {30, -34.88}, {40, -29.03}, {50, -23.19}, {60, -17.34}, {70, -12.60}, {80, -8.27}, {90, -3.94}, {100, 0}}

func clamp(v, low, high int) int { return max(low, min(high, v)) }

func StationDB(index int) float64 {
	if index <= 0 {
		return math.Inf(-1)
	}
	index = min(index, Max)
	for i := 1; i < len(station); i++ {
		a, b := station[i-1], station[i]
		if index <= b.index {
			return a.db + (b.db-a.db)*float64(index-a.index)/float64(b.index-a.index)
		}
	}
	return 0
}

func Register(index int) int {
	if index <= 0 {
		return 0
	}
	return int(math.Floor(207.5 + StationDB(index)*2))
}

func PerceivedDB(percent float64) float64 {
	if percent <= 0 {
		return math.Inf(-1)
	}
	if percent < 1 {
		return floor + 20*math.Log10(percent)
	}
	return floor * (100 - math.Min(percent, 100)) / 99
}

func Gain(percent float64) float64 {
	if percent <= 0 {
		return 0
	}
	return math.Pow(10, PerceivedDB(percent)/20)
}

func nearest(db float64) int {
	if math.IsInf(db, -1) {
		return 0
	}
	best, gap := 1, math.Inf(1)
	for i := 1; i <= Max; i++ {
		if d := math.Abs(StationDB(i) - db); d < gap-1e-9 {
			best, gap = i, d
		}
	}
	return best
}

func Index(percent int, scale string) int {
	percent = clamp(percent, 0, Max)
	if scale == Even {
		return nearest(PerceivedDB(float64(percent)))
	}
	return percent
}

func Percent(index int, scale string) int {
	index = clamp(index, 0, Max)
	if scale != Even || index == 0 {
		return index
	}
	return clamp(int(math.Round(100-StationDB(index)*99/floor)), 1, Max)
}
