package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

func bridgeAt(t *testing.T) {
	old := []string{qbDir, qbHash, previousBridge}
	qbDir = dirTest(t)
	t.Cleanup(func() { qbDir, qbHash, previousBridge = old[0], old[1], old[2] })
}
func turnLog(t *testing.T, p string) {
	b, e := os.ReadFile(p)
	mustOK(t, e)
	mustOK(t, os.WriteFile(p+".rotating", b, 0600))
	if e := os.Rename(p+".1", p+".2"); e != nil && !os.IsNotExist(e) {
		t.Fatal(e)
	}
	mustOK(t, os.Rename(p+".rotating", p+".1"))
	mustOK(t, os.Truncate(p, 0))
}
func TestCopyTruncate(t *testing.T) {
	p := dirTest(t) + "/bridge.log"
	addLog(t, p, spoken(0, 1))
	first, e := os.Stat(p)
	mustOK(t, e)
	r := &reading{t: t, path: p}
	r.want("")
	addLog(t, p, spoken(1, 2))
	r.want("2")
	for i := range 3 {
		n := 10 * (i + 1)
		addLog(t, p, strings.Repeat(strings.Repeat("z", 900)+"\n", 800)+spoken(2+i, n))
		turnLog(t, p)
		now, e := os.Stat(p)
		mustOK(t, e)
		expect(t, os.SameFile(first, now) && now.Size() == 0)
		addLog(t, p, spoken(2+i, n+1))
		r.want(fmt.Sprintf("%d %d", n, n+1))
	}
	addLog(t, p, spoken(9, 50))
	turnLog(t, p)
	r.want("50")
	addLog(t, p, spoken(9, 51))
	r.want("51")
}
func TestLogRenamed(t *testing.T) {
	bridgeAt(t)
	a, b := qbDir+"/bridge-test.log", qbDir+"/bridge.log"
	at := func(p string, sec int) {
		mustOK(t, os.Chtimes(p, historyT0, historyT0.Add(time.Duration(sec)*time.Second)))
	}
	expect(t, bridgeLog() == a)
	addLog(t, b, spoken(0, 1))
	at(b, 0)
	addLog(t, a, spoken(1, 2))
	at(a, 1)
	expect(t, bridgeLog() == a)
	r := &reading{t: t, path: a}
	r.want("")
	addLog(t, a, spoken(2, 3))
	at(a, 2)
	addLog(t, b, spoken(3, 4))
	at(b, 3)
	expect(t, bridgeLog() == b)
	r.path = b
	r.want("3")
	addLog(t, b, spoken(4, 5))
	r.want("5")
	r.path = a
	r.want("")
	addLog(t, a, spoken(5, 6))
	r.want("6")
}
func TestTailAfterTruncate(t *testing.T) {
	bridgeAt(t)
	p := qbDir + "/bridge.log"
	n := envTest(t)
	row := func(i int) string {
		return logRow(i, fmt.Sprintf(`"route":"llm","tts":"piper","reason":"ok","chunks":%d,"total_ms":%d`, 9+i, 100+i))
	}
	count := func() (v struct {
		Count  int
		Events []Metric
	}) {
		r := n.handle(Request{Op: "events"})
		expect(t, r.OK)
		mustOK(t, json.Unmarshal(r.Data, &v))
		n.cache = map[string]cached{}
		return v
	}
	last := func() (at int64) {
		tailBridge(16<<10, func(b []byte) {
			if m, ok := voiceLine(b); ok {
				at = m.Time
			}
		})
		return at
	}
	addLog(t, p, row(0)+row(1))
	expect(t, count().Count == 2 && last() == historyT0.Unix()+1)
	turnLog(t, p)
	expect(t, count().Count == 2 && last() == historyT0.Unix()+1)
	addLog(t, p, row(2))
	v := count()
	expect(t, v.Count == 3 && last() == historyT0.Unix()+2)
	expect(t, v.Events[0].Latency == 102 && v.Events[2].Latency == 100 && v.Events[0].Parts == 11)
	addLog(t, p, strings.Repeat(strings.Repeat("z", 1000)+"\n", 1100))
	expect(t, count().Count == 0)
	turnLog(t, p)
	addLog(t, p, row(3))
	expect(t, count().Count == 1 && last() == historyT0.Unix()+3)
}
func TestForeignBridge(t *testing.T) {
	bridgeAt(t)
	n := envTest(t)
	s := n.store
	s.validator = s.validateEdit
	s.apply = s.applyFile
	bin := qbDir + "/quasar-bridge"
	mustOK(t, os.WriteFile(bin, []byte("new bridge"), 0700))
	addLog(t, bridgeLog(), spoken(0, 1))
	before, e := os.ReadFile(s.files["external"])
	mustOK(t, e)
	doc, e := s.read("external")
	mustOK(t, e)
	var v Ext
	mustOK(t, json.Unmarshal(doc.Public, &v))
	v.Timeout += 100
	refuse := func(text string) {
		t.Helper()
		for _, q := range []Request{{Op: "save", Item: "external", Rev: sum(doc.Full), Data: packed(v), Confirm: "save"}, {Op: "reload", Confirm: "reload"}} {
			r := n.handle(q)
			if r.OK || !strings.Contains(r.Error, text) {
				t.Fatalf("%s: %+v", q.Op, r)
			}
		}
		now, e := os.ReadFile(s.files["external"])
		mustOK(t, e)
		left, e := os.ReadDir(s.dir)
		mustOK(t, e)
		expect(t, string(now) == string(before) && len(left) == 0)
	}
	refuse("Мост другой сборки")
	for _, q := range []Request{{Op: "sample"}, {Op: "events"}, {Op: "budget"}, {Op: "catalog"}, {Op: "read", Item: "rules"}, {Op: "read", Item: "external"}} {
		r := n.handle(q)
		if !r.OK {
			t.Fatalf("%s: %s", q.Op, r.Error)
		}
	}
	qbHash = sum([]byte("new bridge"))
	expect(t, hashOK(bin, qbHash, previousBridge))
	refuse("Мост не запущен или не перезапущен")
	mustOK(t, os.WriteFile(bin, []byte("old bridge"), 0700))
	refuse("Мост другой сборки")
	previousBridge = sum([]byte("old bridge"))
	expect(t, hashOK(bin, qbHash, previousBridge))
	refuse("Мост не запущен или не перезапущен")
	mustOK(t, os.Chmod(bin, 0722))
	refuse(errPerm.Error())
	expect(t, !hashOK(bin, "", qbHash) && !hashOK(qbDir+"/none", "", qbHash))
}
func TestPiperDir(t *testing.T) {
	if _, e := os.Stat(home); e == nil {
		t.Skip("здесь есть настоящий каталог Termux")
	}
	e := piperRestart(dirTest(t) + "/backups")
	expect(t, e != nil && strings.Contains(e.Error(), "Каталог Piper"))
}
