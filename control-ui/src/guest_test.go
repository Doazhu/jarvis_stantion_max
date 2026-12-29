package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

func followups(t *testing.T, n *Node, v any) []byte {
	t.Helper()
	var m rawMap
	mustOK(t, json.Unmarshal(sample(t), &m))
	if v != nil {
		m["voice_followups"] = packed(v)
	}
	b := packed(m)
	mustOK(t, atomicFile(n.store.files["rules"], b))
	return b
}
func pressMode(t *testing.T, n *Node, mode string) Reply {
	t.Helper()
	d, e := n.store.read("options")
	mustOK(t, e)
	return n.handle(Request{Op: "mode", Confirm: "mode", Item: mode, Rev: sum(d.Full)})
}
func bridgeGuest(t *testing.T, n *Node) string {
	t.Helper()
	b, e := os.ReadFile(n.store.files["rules"])
	mustOK(t, e)
	var m rawMap
	mustOK(t, json.Unmarshal(b, &m))
	var v bytes.Buffer
	if len(m["voice_followups"]) == 0 {
		return ""
	}
	mustOK(t, json.Compact(&v, m["voice_followups"]))
	return v.String()
}
func TestGuestFollowsBridge(t *testing.T) {
	n := envTest(t)
	var calls []string
	n.store.apply = func(k string, _, full []byte) error {
		disk, e := os.ReadFile(n.store.files[k])
		mustOK(t, e)
		expect(t, bytes.Equal(disk, full))
		calls = append(calls, k)
		return nil
	}
	step := func(mode, guest string, want ...string) {
		t.Helper()
		calls = nil
		if r := pressMode(t, n, mode); !r.OK {
			t.Fatal(mode, r.Error)
		}
		if got := bridgeGuest(t, n); got != guest || !slices.Equal(calls, want) {
			t.Fatalf("%s: мост=%s вызовы=%v", mode, got, calls)
		}
	}
	followups(t, n, object{"enabled": true, "extra": 7})
	step("guest", `{"enabled":true,"extra":7,"guest_mode":true}`, "rules", "options")
	step("guest", `{"enabled":true,"extra":7,"guest_mode":true}`)
	step("night", `{"enabled":true,"extra":7,"guest_mode":false}`, "rules", "options")
	step("normal", `{"enabled":true,"extra":7,"guest_mode":false}`, "options")
	step("guest", `{"enabled":true,"extra":7,"guest_mode":true}`, "rules", "options")
	followups(t, n, object{"enabled": true})
	step("guest", `{"enabled":true,"guest_mode":true}`, "rules")
	step("normal", `{"enabled":true,"guest_mode":false}`, "rules", "options")

	d, e := n.store.read("options")
	mustOK(t, e)
	var m rawMap
	mustOK(t, json.Unmarshal(d.Public, &m))
	m["guest"] = packed(object{"enabled": true})
	calls = nil
	r := n.handle(Request{Op: "save", Item: "options", Rev: sum(d.Full), Data: packed(m), Confirm: "save"})
	expect(t, r.OK && bridgeGuest(t, n) == `{"enabled":true,"guest_mode":true}` && slices.Equal(calls, []string{"rules", "options"}))
	snaps, e := n.store.snapshots()
	mustOK(t, e)
	i := slices.IndexFunc(snaps, func(s snapshot) bool { return s.Key == "options" })
	expect(t, i >= 0 && slices.ContainsFunc(snaps, func(s snapshot) bool { return s.Key == "rules" && s.Why == "mode" }))
	d, e = n.store.read("options")
	mustOK(t, e)
	r = n.handle(Request{Op: "restore", Item: "options", Rev: sum(d.Full), Data: packed(snaps[i].ID), Confirm: "restore"})
	expect(t, r.OK && bridgeGuest(t, n) == `{"enabled":true,"guest_mode":false}`)
}
func TestGuestLeavesOldBridge(t *testing.T) {
	n := envTest(t)
	n.store.validator = func([]byte) error { return errors.New("лишняя проверка моста") }
	n.store.apply = func(k string, _, _ []byte) error {
		expect(t, k == "options")
		return nil
	}
	for _, v := range []any{nil, json.RawMessage("null")} {
		before := followups(t, n, v)
		for _, mode := range []string{"guest", "normal"} {
			r := pressMode(t, n, mode)
			now, e := os.ReadFile(n.store.files["rules"])
			mustOK(t, e)
			expect(t, r.OK && bytes.Equal(before, now) && !bytes.Contains(r.Data, []byte("notice")))
		}
	}
}
func TestGuestWithFollowupsOff(t *testing.T) {
	const on, off = `{"enabled":false,"guest_mode":true}`, `{"enabled":false,"guest_mode":false}`
	n := envTest(t)
	check, apply := n.store.validator, n.store.apply
	step := func(mode, bridge string, warned bool) {
		t.Helper()
		r := pressMode(t, n, mode)
		d, e := n.store.read("options")
		mustOK(t, e)
		if !r.OK || bridgeGuest(t, n) != bridge || guestOn(d.Full) != (mode == "guest") || bytes.Contains(r.Data, []byte("Мост не переключён")) != warned {
			t.Fatalf("%s: мост=%s %s %s", mode, bridgeGuest(t, n), r.Data, r.Error)
		}
	}
	followups(t, n, object{"enabled": false})
	step("guest", on, false)
	step("normal", off, false)
	n.store.validator = func([]byte) error { return userError("Мост не запущен") }
	step("guest", off, true)
	step("guest", off, true)
	list, e := n.store.snapshots()
	mustOK(t, e)
	count := map[string]int{}
	for _, v := range list {
		count[v.Key]++
	}
	expect(t, count["rules"] == 2 && count["options"] == 3)
	n.store.validator = check
	step("guest", on, false)
	n.store.apply = func(k string, a, b []byte) error {
		if k == "rules" {
			return errConflict
		}
		return apply(k, a, b)
	}
	step("night", on, true)
	n.store.apply = apply
	step("night", off, false)

	broken := []byte("{")
	mustOK(t, atomicFile(n.store.files["rules"], broken))
	r := pressMode(t, n, "guest")
	now, e := os.ReadFile(n.store.files["rules"])
	mustOK(t, e)
	expect(t, r.OK && bytes.Equal(now, broken) && bytes.Contains(r.Data, []byte("Мост не переключён")))
	mustOK(t, os.Remove(n.store.files["rules"]))
	r = pressMode(t, n, "normal")
	expect(t, r.OK && bytes.Contains(r.Data, []byte("Мост не переключён")))

	before := followups(t, n, object{"enabled": false})
	moved := false
	n.store.apply = func(k string, _, full []byte) error {
		moved = moved || k == "rules" && bridgeGuest(t, n) == on
		if k == "options" && guestOn(full) {
			return errConflict
		}
		return nil
	}
	r = pressMode(t, n, "guest")
	d, e := n.store.read("options")
	mustOK(t, e)
	now, e = os.ReadFile(n.store.files["rules"])
	mustOK(t, e)
	expect(t, moved && !r.OK && !guestOn(d.Full) && bytes.Equal(before, now))
}
func TestGuestRefusedTogether(t *testing.T) {
	n := envTest(t)
	bridge := followups(t, n, object{"enabled": true})
	panel, e := os.ReadFile(n.store.files["options"])
	mustOK(t, e)
	same := func(r Reply, text string) {
		t.Helper()
		b, e := os.ReadFile(n.store.files["rules"])
		mustOK(t, e)
		o, e := os.ReadFile(n.store.files["options"])
		mustOK(t, e)
		if r.OK || !strings.Contains(r.Error, text) || !bytes.Equal(b, bridge) || !bytes.Equal(o, panel) {
			t.Fatalf("%+v", r)
		}
	}
	check := n.store.validator
	n.store.validator = func([]byte) error { return userError("Мост другой сборки") }
	same(pressMode(t, n, "guest"), "Мост другой сборки")
	list, e := n.store.snapshots()
	mustOK(t, e)
	expect(t, len(list) == 0)
	n.store.validator = check
	for _, bad := range []string{"rules", "options"} {
		live := map[string][]byte{"rules": bridge, "options": panel}
		n.store.apply = func(k string, _, full []byte) error {
			if k == bad && !bytes.Equal(full, map[string][]byte{"rules": bridge, "options": panel}[k]) {
				return errConflict
			}
			live[k] = full
			return nil
		}
		same(pressMode(t, n, "guest"), "Возвращены прежние настройки")
		expect(t, bytes.Equal(live["rules"], bridge) && bytes.Equal(live["options"], panel))
	}
	n.store.apply = func(k string, _, full []byte) error {
		if k == "options" || bytes.Equal(full, bridge) {
			return errConflict
		}
		return nil
	}
	r := pressMode(t, n, "guest")
	expect(t, !r.OK && strings.Contains(r.Error, "Гостевой режим моста не возвращён"))
}
func TestSpeechDetails(t *testing.T) {
	bridgeAt(t)
	at := time.Now().UTC().Format(time.RFC3339Nano)
	speech := func(tag, more string) string {
		return `{"time":"` + at + `","msg":"external_tts","request":"` + tag + `","route":"llm","tts":"piper","reason":"ok","total_ms":900` + more + "}\n"
	}
	status := func(tag, more string) string {
		return `{"time":"` + at + `","msg":"native_playback_status","request":"` + tag + `","error_class":"none"` + more + "}\n"
	}
	addLog(t, bridgeLog(), speech("00000001", `,"chunks":2`)+
		status("00000001", `,"playback_reported":true`)+
		status("00000002", `,"interruption_spotted":true,"player_start_after_first_chunk":150,"player_start_after_last_chunk":-7850`)+
		speech("00000002", `,"chunks":64,"segments":3,"first_audio_ms":1430.5,"underruns":0,"played_ms":9100,"end":"cancelled"`)+
		status("00000002", `,"interruption_spotted":false`)+
		speech("00000003", `,"chunks":5,"first_audio_ms":null,"underruns":2,"played_ms":0,"end":"private-test"`)+
		speech("00000004", `,"chunks":65,"end":"complete"`)+
		speech("00000005", `,"first_audio_ms":-1,"underruns":1e12,"played_ms":-5,"end":"cut"`)+
		status("private-test", `,"interruption_spotted":true`)+
		status("00000005", `,"interruption_spotted":"private-test"`))
	r := (&Node{role: "station"}).journal("events")
	var v struct{ Events []json.RawMessage }
	mustOK(t, json.Unmarshal(r.Data, &v))
	expect(t, r.OK && len(v.Events) == 4 && !bytes.Contains(r.Data, []byte("private-test")) && !bytes.Contains(r.Data, []byte("0000000")))
	keys := []string{"first_audio_ms", "underruns", "played_ms", "end", "interruption_spotted", "player_start_after_first_chunk", "player_start_after_last_chunk"}
	for i, want := range []string{
		"[null,null,null,null,null,null,null]",
		`[1430,0,9100,"cancelled",true,150,-7850]`,
		"[null,2,0,null,null,null,null]",
		`[null,null,null,"cut",null,null,null]`,
	} {
		var row map[string]any
		mustOK(t, json.Unmarshal(v.Events[i], &row))
		var got []any
		for _, k := range keys {
			got = append(got, row[k])
		}
		if b, _ := json.Marshal(got); string(b) != want {
			t.Fatalf("строка %d: %s", i, b)
		}
	}
}
