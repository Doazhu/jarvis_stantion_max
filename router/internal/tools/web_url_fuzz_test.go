package tools

import (
	"net/netip"
	"strings"
	"testing"
	"unicode"
)

func FuzzValidateWebURL(f *testing.F) {
	for _, seed := range []struct {
		raw  string
		want bool
	}{
		{"https://example.com/", true},
		{"http://example.org:80/text?q=rain", true},
		{"https://example.net:443/a%20b", true},
		{"", false},
		{"/relative", false},
		{"ftp://example.com/", false},
		{"http://localhost/", false},
		{"http://[::1]/", false},
		{"https://example.com:8080/", false},
	} {
		if got, err := ValidateWebURL(seed.raw); (got != nil && err == nil) != seed.want {
			f.Fatal("unexpected seed classification")
		}
		f.Add(seed.raw)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		u, err := ValidateWebURL(raw)
		if err != nil {
			if u != nil {
				t.Fatal("rejected target returned a URL")
			}
			return
		}
		if u == nil || !u.IsAbs() || u.Hostname() == "" || u.User != nil || u.Opaque != "" {
			t.Fatal("accepted target is not an absolute URL without credentials")
		}
		if u.Scheme != "http" && u.Scheme != "https" {
			t.Fatal("accepted unsupported scheme")
		}
		if port := u.Port(); port != "" && port != "80" && port != "443" {
			t.Fatal("accepted unsupported port")
		}
		if len(raw) > 2048 || strings.ContainsFunc(raw, func(r rune) bool {
			return unicode.IsControl(r) || unicode.IsSpace(r)
		}) {
			t.Fatal("accepted target outside the input envelope")
		}
		if addr, err := netip.ParseAddr(strings.TrimSuffix(u.Hostname(), ".")); err == nil {
			addr = addr.Unmap()
			if !addr.IsGlobalUnicast() || addr.IsPrivate() {
				t.Fatal("accepted a non-public IP literal")
			}
		}
	})
}
