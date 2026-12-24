package providers

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type roundtrip func(*http.Request) (*http.Response, error)

func (rt roundtrip) RoundTrip(req *http.Request) (*http.Response, error) { return rt(req) }
func reply(code int, body string) (*http.Response, error) {
	return &http.Response{StatusCode: code, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
}
func dummy(h roundtrip) *Client {
	return &Client{now: time.Now, giga: &http.Client{Transport: h}, polza: &http.Client{Transport: h}, auth: secrets{basic: "mock", scope: "GIGACHAT_API_PERS", polza: "opaque"}}
}
func TestCacheUUIDScopeAnd401(t *testing.T) {
	now := time.Unix(1700000000, 0)
	uuid := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	ids := map[string]bool{}
	calls, fail := 0, 0
	c := dummy(func(r *http.Request) (*http.Response, error) {
		if r.Header.Get("Accept") != "application/json" {
			t.Fatal("accept")
		}
		if r.URL.String() == OAuthURL {
			id := r.Header["RqUID"][0]
			if ids[id] || !uuid.MatchString(id) {
				t.Fatal("rq uid")
			}
			ids[id] = true
			body, _ := io.ReadAll(r.Body)
			if string(body) != "scope=GIGACHAT_API_PERS" || r.Method != "POST" || r.Header.Get("Content-Type") != "application/x-www-form-urlencoded" || r.Header.Get("Authorization") != "Basic mock" {
				t.Fatal("wrong OAuth form")
			}
			out, _ := json.Marshal(map[string]any{"access_token": fmt.Sprint(len(ids)), "expires_at": now.Add(30 * time.Minute).UnixMilli()})
			return reply(200, string(out))
		}
		if r.URL.String() != GigaURL+"/models" || r.Header.Get("Authorization") != fmt.Sprint("Bearer ", len(ids)) {
			t.Fatal("wrong auth/host")
		}
		calls++
		if fail > 0 {
			fail--
			return reply(401, "")
		}
		return reply(200, `{"data":[{"id":"GigaChat-2"}]}`)
	})
	c.now = func() time.Time { return now }
	check := func(expected int, code int) {
		t.Helper()
		_, names, m := c.Catalog(context.Background(), "none")
		ok := len(names) == 1 && names[0] == GigaLite
		if len(ids) != expected || m.HTTP != code || ok != (code == 200) {
			t.Fatal("unexpected auth count/status", len(ids), m)
		}
	}
	check(1, 200)
	now = now.Add(27*time.Minute + 59*time.Second)
	check(1, 200)
	now = now.Add(time.Second)
	check(2, 200)
	fail = 1
	check(3, 200)
	fail = 2
	check(4, 401)
	if calls != 7 {
		t.Fatal("401 retry count", calls)
	}
}
func TestConcurrentRefresh(t *testing.T) {
	var n atomic.Int64
	c := dummy(func(r *http.Request) (*http.Response, error) { n.Add(1); return reply(200, `{"access_token":"test"}`) })
	var wg sync.WaitGroup
	for range 64 {
		wg.Go(func() {
			_, m := c.access(context.Background())
			if m.Issue != "" {
				t.Error("refresh")
			}
		})
	}
	wg.Wait()
	if n.Load() != 1 {
		t.Fatal("refresh storm")
	}
}
func TestRootAndIsolation(t *testing.T) {
	b, e := os.ReadFile("../../certs/russian_trusted_root_ca.pem")
	if e != nil {
		t.Fatal(e)
	}
	pool, e := rootPool(b, RootFingerprint)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = rootPool(append(b, b...), RootFingerprint); e == nil {
		t.Fatal("extra root")
	}
	if _, e = rootPool(b, "fake"); e == nil {
		t.Fatal("fingerprint mismatch")
	}
	if _, e = rootPool([]byte("invalid"), RootFingerprint); e == nil {
		t.Fatal("bad pem")
	}
	c := httpClient(pool)
	if c.Transport.(*http.Transport).TLSClientConfig.RootCAs != pool || c.CheckRedirect(nil, nil) != http.ErrUseLastResponse {
		t.Fatal("tls or redirect")
	}
}
func TestSecretFilePrivateAndInert(t *testing.T) {
	f := filepath.Join(t.TempDir(), "example")
	body := "export GIGACHAT_AUTH_KEY='dummy=='\r\nGIGACHAT_SCOPE=GIGACHAT_API_PERS\nDEEPSEEK_API_KEY=\"redacted\"\n"
	if os.WriteFile(f, []byte(body), 0600) != nil {
		t.Fatal("write")
	}
	s, err := readSecrets(f)
	if err != nil || s.basic != "dummy==" || s.polza != "redacted" {
		t.Fatal("format")
	}
	if os.Symlink(f, f+".alias") != nil {
		t.Fatal("link")
	}
	if _, e := readSecrets(f + ".alias"); e == nil {
		t.Fatal("symlink accepted")
	}
	if os.Chmod(f, 0644) != nil {
		t.Fatal("chmod")
	}
	if _, e := readSecrets(f); e == nil {
		t.Fatal("open perms")
	}
	if os.Chmod(f, 0600) != nil {
		t.Fatal("chmod")
	}
	for _, bad := range []string{body + body, strings.ReplaceAll(body, "PERS", "CORP"), strings.ReplaceAll(body, "dummy", "$(touch file)")} {
		if os.WriteFile(f, []byte(bad), 0600) != nil {
			t.Fatal("write")
		}
		if _, e := readSecrets(f); e == nil {
			t.Fatal("unsafe config")
		}
	}
}

func TestEnvAngleWrappers(t *testing.T) {
	file := filepath.Join(t.TempDir(), "dummy")
	src := "GIGACHAT_AUTH_KEY=<Y2xpZW50OnNlY3JldA==>\nGIGACHAT_SCOPE=GIGACHAT_API_PERS\nDEEPSEEK_API_KEY=<demo>\n"
	if e := os.WriteFile(file, []byte(src), 0600); e != nil {
		t.Fatal(e)
	}
	sc, e := readSecrets(file)
	c := Client{auth: sc}
	if e != nil || !c.ValidBasic() || sc.polza != "demo" {
		t.Fatal("angle brackets")
	}
	original, _ := os.ReadFile(file)
	if string(original) != src {
		t.Fatal("read changed file")
	}
}
