package providers

import (
	"context"
	"crypto/x509"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"sync/atomic"
	"testing"
	"time"
)

func TestLocalKeepAlive(t *testing.T) {
	var requests atomic.Int64
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch requests.Add(1) {
		case 2:
			w.WriteHeader(401)
		case 5:
			w.WriteHeader(429)
		case 9:
			w.WriteHeader(500)
		}
		w.Write([]byte("{}"))
	}))
	defer s.Close()
	certs := x509.NewCertPool()
	certs.AddCert(s.Certificate())
	c := httpClient(certs)
	defer c.CloseIdleConnections()
	tr := c.Transport.(*http.Transport)
	if tr.MaxIdleConnsPerHost != 2 || tr.IdleConnTimeout != 60*time.Second || tr.DisableKeepAlives || tr.TLSClientConfig.InsecureSkipVerify {
		t.Fatal("transport")
	}
	var reused atomic.Int64
	trace := &httptrace.ClientTrace{GotConn: func(conn httptrace.GotConnInfo) {
		if conn.Reused {
			reused.Add(1)
		}
	}}
	for i := range 24 {
		r, e := http.NewRequestWithContext(httptrace.WithClientTrace(context.Background(), trace), http.MethodGet, s.URL, nil)
		if e != nil {
			t.Fatal(e)
		}
		_, m := send(c, r)
		expect := map[int]int{1: 401, 4: 429, 8: 500}[i]
		if expect == 0 {
			expect = 200
		}
		if m.HTTP != expect || (expect == 200 && m.Issue != "") {
			t.Fatal(m.Issue)
		}
	}
	if reused.Load() != 23 {
		t.Fatal("TLS connection not reused")
	}
	t.Logf("offline TLS requests=24 reused=%d", reused.Load())
}
