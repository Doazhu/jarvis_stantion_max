package main

import (
	"bytes"
	"testing"
)

func FuzzCorpusRow(f *testing.F) {
	for _, raw := range []string{`{"id":"fixed","group":"synthetic","text":"Проверка данных","expect":{"rule":"assistant","route":"llm"},"source":"qa"}`, `{"id":"a","group":"test","text":"синтетический текст","expect":{"rule":"jarvis_default","route":"llm"},"source":"qa"}`, `{`, ``} {
		f.Add([]byte(raw), true)
		f.Add([]byte(raw), false)
	}
	f.Fuzz(func(t *testing.T, raw []byte, gold bool) {
		if len(raw) > 65536 {
			return
		}
		read := func(raw []byte, fn func(sample)) error {
			return scanCorpus(bytes.NewReader(raw), "synthetic", map[string]bool{}, map[string]sample{}, gold, fn)
		}
		var count int
		err := read(raw, func(s sample) {
			count++
			k := key(s.Text)
			if k == "" || key(k) != k || !s.Expect.valid(gold) || s.Source == "" {
				t.Fatal("accepted row violates eval invariants")
			}
		})
		if err == nil && count > 0 {
			dup := append(append(append([]byte(nil), bytes.TrimSuffix(raw, []byte{'\n'})...), '\n'), raw...)
			if err := read(dup, func(sample) {}); err == nil {
				t.Fatal("duplicate accepted")
			}
		}
	})
}
