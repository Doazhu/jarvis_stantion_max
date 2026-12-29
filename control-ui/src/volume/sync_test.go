package volume

import (
	"bytes"
	"math"
	"os"
	"regexp"
	"strconv"
	"testing"
)

func TestSameAsRouter(t *testing.T) {
	for _, name := range []string{"curve.go", "config.go"} {
		a, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile("../../../router/internal/volume/" + name)
		if err != nil {
			t.Skip("исходники роутера недоступны")
		}
		if !bytes.Equal(a, b) {
			t.Fatal(name, "расходится с роутером")
		}
	}
}

func TestEveryPercent(t *testing.T) {
	last := 0.0
	for p := 1; p <= 100; p++ {
		g := Gain(float64(p))
		if g <= last {
			t.Fatal("кривая не растёт", p)
		}
		if step := 20 * math.Log10(g/last); p > 1 && (step < .5 || step > .6) {
			t.Fatal("неровный шаг", p, step)
		}
		last = g
	}
	if last != 1 {
		t.Fatal(last)
	}
}

func TestSameAsWeb(t *testing.T) {
	src, err := os.ReadFile("../web/volume.js")
	if err != nil {
		t.Fatal(err)
	}
	table := regexp.MustCompile(`(?m)^export const STATION=(.+)$`).FindSubmatch(src)
	if table == nil {
		t.Fatal("нет таблицы")
	}
	rows := regexp.MustCompile(`\[(\d+),(-?[\d.]+)\]`).FindAllSubmatch(table[1], -1)
	if len(rows) != len(station) {
		t.Fatal(len(rows))
	}
	for i, r := range rows {
		index, _ := strconv.Atoi(string(r[1]))
		db, _ := strconv.ParseFloat(string(r[2]), 64)
		if index != station[i].index || db != station[i].db {
			t.Fatal(index, db, station[i])
		}
	}
	if !bytes.Contains(src, []byte("export const FLOOR=-53.75\n")) || floor != -53.75 {
		t.Fatal("разный пол")
	}
}
