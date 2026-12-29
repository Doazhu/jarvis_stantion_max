package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestPrivateInterface(t *testing.T) {
	a, seen := makeApp(t)
	root, e := os.MkdirTemp("", "jc-")
	if e != nil {
		t.Fatal(e)
	}
	defer os.RemoveAll(root)
	a.persona.update(func(s *voiceState) { s.Openings = []string{"private-mark"}; s.Jokes = []string{"hidden-mark"} })
	a.cfg.StatusToken = "sensitive-marker"
	l, e := a.privateListener(root)
	if e != nil {
		t.Fatal(e)
	}
	defer l.Close()
	path := filepath.Join(root, "jarvis-control.sock")
	st, e := os.Stat(path)
	if e != nil || st.Mode().Perm() != 0600 {
		t.Fatal("socket")
	}
	client := &http.Client{Transport: &http.Transport{DialContext: func(c context.Context, _, _ string) (net.Conn, error) {
		return net.DialTimeout("unix", path, time.Second)
	}}}
	defer client.CloseIdleConnections()
	r, e := client.Get("http://control.internal/meta")
	if e != nil {
		t.Fatal(e)
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(r.Body)
	if r.StatusCode != 200 || !strings.Contains(string(b), `"openings":1`) || strings.Contains(string(b), "mark") || strings.Contains(string(b), "access_token") {
		t.Fatal("metadata")
	}
	rr := httptest.NewRecorder()
	a.mux().ServeHTTP(rr, httptest.NewRequest("GET", "http://control.internal/meta", nil))
	if rr.Code != 404 {
		t.Fatal("public")
	}
	before, _ := os.ReadFile(filepath.Join(a.persona.dir, stateName))
	x := stateChange{Expected: fmt.Sprintf("%x", sha256.Sum256(before)), Operation: "clear"}
	if !a.persona.change(x) || a.persona.change(x) || a.meta().Openings != 0 || len(*seen) != 0 {
		t.Fatal("clear or compare-and-swap")
	}
	b, _ = os.ReadFile(filepath.Join(a.persona.dir, stateName))
	recovery := stateChange{Expected: fmt.Sprintf("%x", sha256.Sum256(b)), Operation: "recover", Language: "off", Memory: &voiceState{Profanity: "off", Openings: []string{"test-open"}}}
	if !a.persona.change(recovery) || a.meta().Language != "off" || a.meta().Openings != 1 || len(*seen) != 0 {
		t.Fatal("restore")
	}

}
func TestPanelReloadRace(t *testing.T) {
	a, seen := makeApp(t)
	a.configFile = filepath.Join(a.cfg.DataDir, "router.json")
	c := a.cfg
	c.PrimaryTimeoutS = 13
	c.ThinkReasoningEffort = "low"
	b, _ := json.Marshal(c)
	if os.WriteFile(a.configFile, b, 0600) != nil || !a.policyUpdate() {
		t.Fatal("reload")
	}
	var g sync.WaitGroup
	for k := 0; k < 12; k++ {
		g.Add(1)
		go func() {
			defer g.Done()
			a.policyUpdate()
			if a.current().PrimaryTimeoutS != 13 || a.meta().Effort != "low" {
				t.Error("snapshot")
			}
		}()
	}
	g.Wait()
	c.DataDir = "/"
	b, _ = json.Marshal(c)
	os.WriteFile(a.configFile, b, 0600)
	if a.policyUpdate() || a.current().DataDir != a.cfg.DataDir || len(*seen) != 0 {
		t.Fatal("immutable")
	}
}

func TestMetaNightDuringGuest(t *testing.T) {
	a, _, c, store, _ := configured(t)
	now, zone := time.Now(), time.FixedZone("MSK", 3*3600)
	c.Guest.Enabled = true
	c.Night.Enabled = true
	c.Night.Start, c.Night.End = now.Add(-2*time.Hour).In(zone).Format("15:04"), now.Add(2*time.Hour).In(zone).Format("15:04")
	store(c)
	if m := a.meta(); m.Mode != "guest" || !m.Night || !m.PanelExt {
		t.Fatal("night flag")
	}
	c.Night.Enabled = false
	store(c)
	if m := a.meta(); m.Mode != "guest" || m.Night {
		t.Fatal("night flag stays")
	}
}
