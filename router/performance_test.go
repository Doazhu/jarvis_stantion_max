package main

import (
	"context"
	"fmt"
	"jarvis-router/internal/providers"
	"net/http/httptest"
	"os"
	"runtime"
	"runtime/debug"
	"runtime/metrics"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestHeapProfile(t *testing.T) {
	if os.Getenv("AUDIT_HEAP") != "1" {
		t.Skip("opt-in resource audit")
	}
	// Simulate prompt assembly, mock response path and local routing. No
	// real network, no profile edits, no media command and no synthetic waits.
	cfg := defaults()
	a := &App{cfg: cfg, persona: newPersonaStore("persona")}
	a.client = mockProvider(func(_ context.Context, req providers.Request) providers.Result {
		return providers.Result{Text: "Проверил. Нагрузка в пределах нормы.", Meta: providers.Meta{HTTP: 200}, Input: 811, Output: 11}
	})
	run := func(i int) {
		q := "Как обстоят дела?"
		if i%4 == 0 {
			q = "Подумай, как сделать это лучше."
		}
		answer := a.answer(context.Background(), q, true)
		if !answer.valid {
			t.Fatal("invalid mock")
		}
		if spotifyAction("переключи трек") != nextTV {
			t.Fatal("matcher")
		}
	}
	for i := range 60 {
		run(i)
	}
	runtime.GC()
	var b, m runtime.MemStats
	runtime.ReadMemStats(&b)
	ng := runtime.NumGoroutine()
	t0 := time.Now()
	for i := range 1200 {
		run(i)
	}
	elapsed := time.Since(t0)
	runtime.ReadMemStats(&m)
	var vals = []metrics.Sample{{Name: "/gc/gogc:percent"}, {Name: "/cpu/classes/gc/total:cpu-seconds"}}
	metrics.Read(vals)
	runtime.GC()
	var tail runtime.MemStats
	runtime.ReadMemStats(&tail)
	t.Logf("heapprofile n=1200 gc=%d limit=%d us_call=%.1f alloc_per_call=%d gcs=%d heap_kib=%d peak_reserved_kib=%d net_heap_kib=%d gc_cpu_ms=%.2f pauses_ms=%.2f goroutines=%d/%d",
		vals[0].Value.Uint64(), debug.SetMemoryLimit(-1), float64(elapsed.Microseconds())/1200, (m.TotalAlloc-b.TotalAlloc)/1200, m.NumGC-b.NumGC, m.HeapAlloc/1024, (m.Sys-m.HeapReleased)/1024, (int64(tail.HeapAlloc)-int64(b.HeapAlloc))/1024, vals[1].Value.Float64()*1000, float64(m.PauseTotalNs-b.PauseTotalNs)/1e6, ng, runtime.NumGoroutine())
}
func TestContextBudget(t *testing.T) {
	s := newPersonaStore("persona")
	turn := s.snapshot()
	turn.state.Openings = nil
	turn.state.Jokes = nil
	turn.state.Address = ""
	turn.state.Profanity = "mirror"
	for _, stage := range []string{"primary", "think"} {
		role, q := turn.advanced, "как отличить в Go массив от среза? Ответь одной фразой."
		if stage == "primary" {
			role = turn.primary
			q = "Сколько минут в одном часе? Одно короткое предложение."
		}
		for h := range hints {
			turn.hint = h
			p := turn.prompt(stage)
			parts := strings.Split(p, "\n")
			data := parts[len(parts)-2]
			n := utf8.RuneCountInString
			fmt.Printf("budget %s %d core=%d role=%d state=%d other=%d query=%d system=%d\n", stage, h, n(turn.core), n(role), n(data), n(p)-n(data)-n(role)-n(turn.core), n(q), n(p))
			if stage == "think" {
				break
			}
		}
	}
}
func BenchmarkStages(b *testing.B) {
	for i, q := range []string{"стоп", "дальше", "назад"} {
		b.Run(fmt.Sprintf("match%d", i), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if spotifyAction(q) != i+pauseTV {
					b.Fatal(q)
				}
			}
		})
	}
	b.Run("parseTag", func(b *testing.B) {
		for b.Loop() {
			if !uniqueTVSession(sessionLine) {
				b.Fatal()
			}
		}
	})
	b.Run("formatSSE", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			r := httptest.NewRecorder()
			if writeReply(r, true, "local", modelResult{Text: "Переключаю трек."}) != nil {
				b.Fatal()
			}
		}
	})
}
