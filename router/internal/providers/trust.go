// Package providers is the only outbound model boundary. Endpoints and model
// IDs are allowlisted. Voice payloads and bridge headers cannot override them.
package providers

import (
	"bytes"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	OAuthURL        = "https://ngw.devices.sberbank.ru:9443/api/v2/oauth"
	GigaURL         = "https://api.giga.chat/v1"
	PolzaURL        = "https://polza.ai/api/v1"
	GigaLite        = "GigaChat-2"
	DeepModel       = "deepseek/deepseek-v4.1-flash-1214"
	RootFingerprint = "d26d2d0231b7c39f92cc738512ba54103519e4405d68b5bd703e9788ca8ecf31"
)

type secrets struct{ basic, scope, polza string }
type Client struct {
	auth        secrets
	giga, polza *http.Client
	mu          sync.Mutex
	token       string
	expiry      time.Time
	refresh     chan struct{}
	now         func() time.Time
}

func readSecrets(path string) (secrets, error) {
	var s secrets
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return s, errors.New("secret_open")
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil || !fi.Mode().IsRegular() || fi.Mode().Perm() != 0600 || fi.Size() > 32768 || fi.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) {
		return s, errors.New("secret_permissions")
	}
	b, err := io.ReadAll(io.LimitReader(f, 32769))
	if err != nil || len(b) > 32768 {
		return s, errors.New("secret_read")
	}
	for _, line := range strings.Split(strings.TrimPrefix(string(b), "\ufeff"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		name, v, ok := strings.Cut(strings.TrimPrefix(line, "export "), "=")
		if !ok {
			continue
		}
		var dest *string
		switch strings.TrimSpace(name) {
		case "GIGACHAT_AUTH_KEY":
			dest = &s.basic
		case "GIGACHAT_SCOPE":
			dest = &s.scope
		case "DEEPSEEK_API_KEY":
			dest = &s.polza
		default:
			continue
		}
		v = strings.TrimSpace(v)
		if len(v) >= 2 && (v[0] == '"' || v[0] == '\'') && v[0] == v[len(v)-1] {
			v = v[1 : len(v)-1]
		}
		// Some env files retain a single pair of literal angle brackets
		// copied from documentation. Strip exactly that pair in memory.
		if dest != &s.scope && len(v) > 1 && v[0] == '<' && v[len(v)-1] == '>' {
			v = v[1 : len(v)-1]
		}
		if *dest != "" || v == "" || strings.ContainsAny(v, "<>") || strings.IndexFunc(v, func(r rune) bool { return r < 33 || r > 126 }) >= 0 {
			return s, errors.New("secret_format")
		}
		*dest = v
	}
	if s.basic == "" || s.polza == "" {
		return s, errors.New("secret_missing")
	}
	if s.scope != "GIGACHAT_API_PERS" {
		return s, errors.New("scope_not_personal")
	}
	return s, nil
}

func rootPool(data []byte, expected string) (*x509.CertPool, error) {
	block, rest := pem.Decode(data)
	if block == nil || block.Type != "CERTIFICATE" || len(bytes.TrimSpace(rest)) != 0 {
		return nil, errors.New("ca_pem")
	}
	fp := sha256.Sum256(block.Bytes)
	if hex.EncodeToString(fp[:]) != expected {
		return nil, errors.New("ca_fingerprint")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil || !cert.IsCA || cert.CheckSignatureFrom(cert) != nil {
		return nil, errors.New("ca_signature")
	}
	pool := x509.NewCertPool()
	pool.AddCert(cert)
	return pool, nil
}

// Linux binaries on Android do not always discover its system CA directory.
// Keep these roots separate from the GigaChat-only CA.
func systemPool() (*x509.CertPool, error) {
	if dirs, err := os.ReadDir("/system/etc/security/cacerts"); err == nil {
		pool := x509.NewCertPool()
		added := false
		for _, e := range dirs {
			if !e.Type().IsRegular() {
				continue
			}
			b, err := os.ReadFile(filepath.Join("/system/etc/security/cacerts", e.Name()))
			if err == nil && pool.AppendCertsFromPEM(b) {
				added = true
			}
		}
		if added {
			return pool, nil
		}
	}
	return x509.SystemCertPool()
}
func httpClient(pool *x509.CertPool) *http.Client {
	return &http.Client{Transport: &http.Transport{
		DialContext:         (&net.Dialer{Timeout: 4 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		TLSClientConfig:     &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12},
		TLSHandshakeTimeout: 5 * time.Second,
		MaxIdleConns:        6, MaxIdleConnsPerHost: 2, IdleConnTimeout: 60 * time.Second,
		// Keep the 10s primary and 45s total deadlines authoritative.
		ResponseHeaderTimeout:  44 * time.Second,
		MaxResponseHeaderBytes: 64 << 10,
	}, Timeout: 45 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}
func New(secretPath, ca string) (*Client, error) {
	s, err := readSecrets(secretPath)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(ca)
	if err != nil || len(data) > 32768 {
		return nil, errors.New("ca_read")
	}
	roots, err := rootPool(data, RootFingerprint)
	if err != nil {
		return nil, err
	}
	normal, err := systemPool()
	if err != nil {
		return nil, errors.New("system_ca")
	}
	return &Client{auth: s, now: time.Now, giga: httpClient(roots), polza: httpClient(normal)}, nil
}
func (c *Client) Close() {
	c.giga.CloseIdleConnections()
	c.polza.CloseIdleConnections()
}
