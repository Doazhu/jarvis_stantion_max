package main

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"jarviscontrol/volume"
)

func addonHub(t *testing.T) *Node {
	station := envTest(t)
	station.store.files["audio"] = station.dir + "/smooth-audio.json"
	return hubTest(t, station)
}

type addonView struct {
	Rev    string          `json:"rev"`
	Value  json.RawMessage `json:"value"`
	Notice string          `json:"notice"`
}

func addonRead(t *testing.T, h *Node, k string) addonView {
	t.Helper()
	r := h.handle(Request{Op: "read", Item: k})
	if !r.OK {
		t.Fatal(k, r.Error)
	}
	var v addonView
	mustOK(t, json.Unmarshal(r.Data, &v))
	return v
}

func TestAddonLifecycle(t *testing.T) {
	h := addonHub(t)
	for k, edit := range map[string][3]string{
		"studio": {`"rotate_s":6`, `"rotate_s":7`, `"rotate_s":7`},
		"addons": {`"packs":[]`, `"packs":[{"format":"jarvis-pack","version":1,"id":"my","title":"Мой","rings":[{"id":"a","title":"А","ring":{"pattern":"solid","from":"#FFFFFF","to":"#000000","speed":50,"tail":50,"brightness":37,"night_max":3,"reverse":false}}]}]`, `"brightness":37`},
		"audio":  {`"ramp_ms":400`, `"ramp_ms":650`, `"ramp_ms":650`},
	} {
		v := addonRead(t, h, k)
		next := strings.Replace(string(v.Value), edit[0], edit[1], 1)
		expect(t, next != string(v.Value))
		r := h.handle(Request{Op: "save", Item: k, Rev: v.Rev, Data: json.RawMessage(next)})
		expect(t, !r.OK)
		r = h.handle(Request{Op: "save", Item: k, Rev: v.Rev, Data: json.RawMessage(next), Confirm: "save"})
		if !r.OK {
			t.Fatal(k, r.Error)
		}
		stale := h.handle(Request{Op: "save", Item: k, Rev: v.Rev, Data: json.RawMessage(next), Confirm: "save"})
		expect(t, stale.Error == errConflict.Error())
		now := addonRead(t, h, k)
		expect(t, strings.Contains(string(now.Value), edit[2]))
		var list []snapshot
		mustOK(t, json.Unmarshal(h.handle(Request{Op: "catalog"}).Data, &list))
		id := ""
		for _, s := range list {
			if s.Key == k {
				id = s.ID
			}
		}
		expect(t, id != "")
		data, _ := json.Marshal(id)
		r = h.handle(Request{Op: "restore", Item: k, Rev: now.Rev, Data: data, Confirm: "restore"})
		if !r.OK {
			t.Fatal(k, r.Error)
		}
		expect(t, string(addonRead(t, h, k).Value) == string(v.Value))
	}
}

func TestOldPanelListsCopies(t *testing.T) {
	station := envTest(t)
	station.store.files["audio"] = station.dir + "/smooth-audio.json"
	h := hubTest(t, station)
	save := func(k, from, to string) {
		t.Helper()
		v := addonRead(t, h, k)
		next := strings.Replace(string(v.Value), from, to, 1)
		if r := h.handle(Request{Op: "save", Item: k, Rev: v.Rev, Data: json.RawMessage(next), Confirm: "save"}); !r.OK {
			t.Fatal(k, r.Error)
		}
	}
	for i := range 9 {
		save("studio", `"rotate_s":`+strconv.Itoa(6+i), `"rotate_s":`+strconv.Itoa(7+i))
	}
	save("audio", `"ramp_ms":400`, `"ramp_ms":650`)
	for n, count := range map[*Node]int{h: 7, station: 1} {
		kept, e := os.ReadDir(n.store.dir + "-addon")
		mustOK(t, e)
		expect(t, len(kept) == count)
		old := *n.store
		old.dir += "-old"
		mustOK(t, os.Rename(n.store.dir, old.dir))
		old.files = map[string]string{}
		for k, v := range n.store.files {
			if !addonKey(k) {
				old.files[k] = v
			}
		}
		list, e := old.snapshots()
		mustOK(t, e)
		for _, v := range list {
			expect(t, !addonKey(v.Key))
		}
	}
}

func TestAddonRefusals(t *testing.T) {
	h := addonHub(t)
	v := addonRead(t, h, "studio")
	for _, bad := range []string{`{}`, `null`, `[]`, `{"version":1}`, strings.Replace(string(v.Value), `"rotate_s":6`, `"rotate_s":61`, 1), strings.Replace(string(v.Value), `"rotate_s":6`, `"rotate_s":6,"script":"x"`, 1)} {
		r := h.handle(Request{Op: "save", Item: "studio", Rev: v.Rev, Data: json.RawMessage(bad), Confirm: "save"})
		expect(t, !r.OK && r.Error != "")
	}
	_, e := os.Stat(h.store.files["studio"])
	expect(t, os.IsNotExist(e))
	a := addonRead(t, h, "addons")
	r := h.handle(Request{Op: "save", Item: "addons", Rev: a.Rev, Data: json.RawMessage(`{"version":1,"packs":[{"format":"jarvis-pack","version":1,"id":"weather","title":"X","scenes":[{"id":"a","title":"A","group":"own","speed":1,"brightness":1,"layers":[{"type":"circle","x":1,"y":1,"r":1}]}]}]}`), Confirm: "save"})
	expect(t, !r.OK && strings.Contains(r.Error, "занято"))
	r = h.handle(Request{Op: "pack-check", Data: json.RawMessage(`{"format":"jarvis-pack","version":1,"id":"a","title":"A","scenes":[{"id":"a","title":"A","group":"own","speed":1,"brightness":1,"layers":[{"type":"eval"}]}]}`)})
	expect(t, !r.OK && strings.Contains(r.Error, "layers[0].type"))
}

func TestAddonBroken(t *testing.T) {
	h := addonHub(t)
	mustOK(t, atomicFile(h.store.files["studio"], []byte(`{"version":9}`)))
	v := addonRead(t, h, "studio")
	expect(t, v.Notice != "" && strings.Contains(string(v.Value), `"rotate_s":6`))
	r := h.handle(Request{Op: "save", Item: "studio", Rev: v.Rev, Data: v.Value, Confirm: "save"})
	expect(t, r.OK)
	expect(t, addonRead(t, h, "studio").Notice == "")
}

func TestAudioRollback(t *testing.T) {
	h := addonHub(t)
	station := envTest(t)
	station.store.files["audio"] = station.dir + "/smooth-audio.json"
	station.store.apply = func(k string, old, full []byte) error {
		if k == "audio" && strings.Contains(string(full), "650") {
			return noVolume
		}
		return nil
	}
	h.remote = station.handle
	v := addonRead(t, h, "audio")
	r := h.handle(Request{Op: "save", Item: "audio", Rev: v.Rev, Data: json.RawMessage(strings.Replace(string(v.Value), "400", "650", 1)), Confirm: "save"})
	expect(t, !r.OK)
	expect(t, string(addonRead(t, h, "audio").Value) == string(v.Value))
	c, e := volume.Parse(v.Value)
	mustOK(t, e)
	expect(t, !c.Enabled && !c.Duck.Enabled)
}

func TestVolumeOrders(t *testing.T) {
	n := func(v int) *int { return &v }
	for v := range 101 {
		expect(t, volumeOrder{Percent: n(v)}.valid())
	}
	for _, o := range []volumeOrder{{Delta: n(-1)}, {Delta: n(1)}, {Delta: n(5)}, {FadeS: n(30)}, {Stop: true}, {Percent: n(3), RampMS: n(150)}, {Percent: n(3), RampMS: n(0)}, {Percent: n(3), RampMS: n(1500)}} {
		expect(t, o.valid())
	}
	for _, o := range []volumeOrder{{}, {Percent: n(101)}, {Percent: n(-1)}, {Delta: n(0)}, {Delta: n(101)}, {FadeS: n(0)}, {FadeS: n(3601)}, {Percent: n(1), Delta: n(1)}, {Percent: n(1), RampMS: n(149)}, {Percent: n(1), RampMS: n(1501)}, {Delta: n(1), RampMS: n(300)}, {Stop: true, FadeS: n(3)}} {
		expect(t, !o.valid())
	}
	h := addonHub(t)
	for _, q := range []Request{{Op: "volume-set", Data: json.RawMessage(`{"percent":37}`)}, {Op: "volume-set", Confirm: "volume-set"}, {Op: "volume-set", Confirm: "volume-set", Data: json.RawMessage(`{"percent":37,"cmd":"` + strings.Repeat("x", 300) + `"}`)}, {Op: "volume", Item: "x"}} {
		expect(t, h.handle(q).Error == errLimits.Error())
	}
	expect(t, h.handle(Request{Op: "volume-set", Confirm: "volume-set", Data: json.RawMessage(`{"percent":37,"cmd":"x"}`)}).Error == errData.Error())
}

func TestVolumeReply(t *testing.T) {
	answer := func(code int, body string) *http.Response {
		return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(body))}
	}
	_, e := volumeReply(answer(404, ""))
	expect(t, e == noVolume)
	_, e = volumeReply(answer(500, ""))
	expect(t, e == errConflict)
	_, e = volumeReply(answer(200, `{"ok":false,"error":"/data/secret"}`))
	expect(t, e != nil && !strings.Contains(e.Error(), "secret"))
	v, e := volumeReply(answer(200, `{"ok":true,"enabled":true,"index":37,"steps":100,"percent":37,"db":-30.7}`))
	expect(t, e == nil && *v.Index == 37 && *v.Percent == 37 && v.Target == nil)
}

func TestWebStaysSafe(t *testing.T) {
	list, e := filepath.Glob("web/*")
	mustOK(t, e)
	total := 0
	for _, f := range list {
		b, e := os.ReadFile(f)
		mustOK(t, e)
		total += len(b)
		if filepath.Ext(f) == ".json" && !json.Valid(b) {
			t.Fatal(f)
		}
		if filepath.Ext(f) != ".js" {
			continue
		}
		for _, bad := range []string{"innerHTML", "outerHTML", "insertAdjacentHTML", "document.write", "eval(", "new Function", "importScripts", "http://cdn", "https://"} {
			if strings.Contains(string(b), bad) {
				t.Fatal(f, bad)
			}
		}
	}
	t.Logf("web=%d", total)
	expect(t, total < 320<<10)
	name, kind := asset("/pack-weather.json")
	expect(t, name == "pack-weather.json" && strings.HasPrefix(kind, "application/json"))
}
