package providers

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// All values of Issue are constants. Never return response bodies or network
// error strings to logs, HTTP clients or voice output.
type Meta struct {
	HTTP  int
	Issue string
}

func transportIssue(err error) string {
	var dns *net.DNSError
	var cert *tls.CertificateVerificationError
	var untrusted x509.UnknownAuthorityError
	var badTime x509.CertificateInvalidError
	var ne net.Error
	switch {
	case errors.Is(err, context.Canceled):
		return "cancelled"
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &ne) && ne.Timeout():
		return "timeout"
	case errors.As(err, &dns):
		return "dns"
	case errors.As(err, &untrusted):
		return "tls_untrusted"
	case errors.As(err, &badTime):
		return "tls_invalid"
	case errors.As(err, &cert):
		return "tls_verify"
	}
	return "transport"
}
func uuid4() string {
	var b [16]byte
	rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}
func send(client *http.Client, req *http.Request) ([]byte, Meta) {
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return nil, Meta{Issue: transportIssue(err)}
	}
	defer resp.Body.Close()
	// Return known-small error responses to the connection pool. Do not retain
	// provider error bodies or wait for unbounded/chunked errors.
	if resp.StatusCode >= 400 && resp.ContentLength > 0 && resp.ContentLength <= 8192 {
		defer func() { _, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 8192)) }()
	}
	m := Meta{HTTP: resp.StatusCode}
	if resp.StatusCode == 401 {
		m.Issue = "unauthorized"
		return nil, m
	}
	if resp.StatusCode == 429 {
		m.Issue = "rate_limited"
		return nil, m
	}
	if resp.StatusCode != 200 {
		m.Issue = "http_error"
		if resp.StatusCode != 400 && resp.StatusCode != 403 && resp.StatusCode != 422 {
			return nil, m
		}
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, (2<<20)+1))
	if err != nil {
		m.Issue = transportIssue(err)
		return nil, m
	}
	if len(b) > 2<<20 {
		m.Issue = "oversize"
		return nil, m
	}
	return b, m
}
func (c *Client) oauth(ctx context.Context) (string, time.Time, Meta) {
	body := url.Values{"scope": {c.auth.scope}}.Encode()
	req, _ := http.NewRequestWithContext(ctx, "POST", OAuthURL, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Authorization", "Basic "+c.auth.basic)
	// Preserve the spelling from the published HTTP/1.1 wire example.
	req.Header["RqUID"] = []string{uuid4()}
	b, m := send(c.giga, req)
	if m.Issue != "" {
		m.Issue = "oauth_" + m.Issue
		if m.HTTP == 400 || m.HTTP == 403 {
			// Classify a rejected request without returning the diagnostic body.
			lower := strings.ToLower(string(b))
			switch {
			case strings.Contains(lower, "rquid"), strings.Contains(lower, "uuid"):
				m.Issue = "oauth_request_id"
			case strings.Contains(lower, "scope"):
				m.Issue = "oauth_scope"
			case strings.Contains(lower, "auth"), strings.Contains(lower, "client"), strings.Contains(lower, "credential"), strings.Contains(lower, "secret"):
				m.Issue = "oauth_credentials"
			case strings.Contains(lower, "blocked"):
				m.Issue = "oauth_blocked"
			case strings.Contains(lower, "form"), strings.Contains(lower, "content-type"):
				m.Issue = "oauth_form"
			}
		}
		return "", time.Time{}, m
	}
	var a struct {
		Token   string `json:"access_token"`
		Expires int64  `json:"expires_at"`
	}
	if json.Unmarshal(b, &a) != nil || a.Token == "" || strings.ContainsAny(a.Token, " \n\t\r") {
		return "", time.Time{}, Meta{m.HTTP, "oauth_invalid"}
	}
	now := c.now()
	expires := now.Add(30 * time.Minute)
	if a.Expires > 0 {
		v := time.UnixMilli(a.Expires)
		if a.Expires < 1e11 {
			v = time.Unix(a.Expires, 0)
		}
		if v.Before(expires) {
			expires = v
		}
	}
	if !expires.After(now) {
		return "", time.Time{}, Meta{m.HTTP, "oauth_expired"}
	}
	return a.Token, expires, m
}

// Only one goroutine refreshes a token. Other callers can cancel without
// waiting for the refresh or spending the rest of their voice budget.
func (c *Client) access(ctx context.Context) (string, Meta) {
	for {
		if err := ctx.Err(); err != nil {
			return "", Meta{Issue: transportIssue(err)}
		}
		c.mu.Lock()
		if c.token != "" && c.now().Add(2*time.Minute).Before(c.expiry) {
			tok := c.token
			c.mu.Unlock()
			return tok, Meta{}
		}
		if pending := c.refresh; pending != nil {
			c.mu.Unlock()
			select {
			case <-ctx.Done():
				return "", Meta{Issue: transportIssue(ctx.Err())}
			case <-pending:
				continue
			}
		}
		c.refresh = make(chan struct{})
		c.mu.Unlock()
		token, until, m := c.oauth(ctx)
		c.mu.Lock()
		if m.Issue == "" {
			c.token = token
			c.expiry = until
		}
		close(c.refresh)
		c.refresh = nil
		c.mu.Unlock()
		return token, m
	}
}

func (c *Client) requestGiga(ctx context.Context, method, path string, body []byte) ([]byte, Meta) {
	for i := 0; i < 2; i++ {
		tok, m := c.access(ctx)
		if m.Issue != "" {
			return nil, m
		}
		req, _ := http.NewRequestWithContext(ctx, method, GigaURL+path, bytes.NewReader(body))
		if len(body) > 0 {
			req.Header.Set("Content-Type", "application/json")
		}
		req.Header.Set("Authorization", "Bearer "+tok)
		b, m := send(c.giga, req)
		if m.HTTP != 401 {
			return b, m
		}
		c.mu.Lock()
		if c.token == tok {
			c.token = ""
			c.expiry = time.Time{}
		}
		c.mu.Unlock()
	}
	return nil, Meta{401, "unauthorized"}
}

// Discovery returns only public model names and the existence of the supplied UUID.
func (c *Client) Catalog(ctx context.Context, supplied string) (bool, []string, Meta) {
	b, m := c.requestGiga(ctx, "GET", "/models", nil)
	if m.Issue != "" {
		return false, nil, m
	}
	var j struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if json.Unmarshal(b, &j) != nil || len(j.Data) == 0 {
		return false, nil, Meta{m.HTTP, "catalog_invalid"}
	}
	var exact bool
	var names []string
	for _, row := range j.Data {
		if row.ID == supplied {
			exact = true
		}
		switch row.ID {
		case "GigaChat", "GigaChat-2", "GigaChat-Pro", "GigaChat-Max", "GigaChat-2-Pro", "GigaChat-2-Max", "GigaChat-Lite", "GigaChat-2-Lite":
			names = append(names, row.ID)
		}
	}
	return exact, names, m
}
