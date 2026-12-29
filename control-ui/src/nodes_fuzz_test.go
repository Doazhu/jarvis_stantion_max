package main

import (
	"net"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"testing"
)

func FuzzNodeAddress(f *testing.F) {
	for _, s := range []string{"https://edge.example.internal:18180/healthz", "http://" + "10." + "0.0.1:65535/healthz", "http://[::1]:18181/healthz", "https://[fd00::1]:443/healthz", "http://192.0.2.1:443/healthz", "http://edge.example:18180/healthz", "http://edge.local/healthz", "http://edge.lan:0/healthz", "http://edge.local:80/healthz?x=1"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, input string) {
		if len(input) > 1024 || checkNodeURL(input) != "" {
			return
		}
		u, err := url.Parse(input)
		if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || strings.ContainsAny(input, "@?#") || !strings.HasPrefix(u.Path, "/") || strings.Contains(u.Path, "..") {
			t.Fatal("accepted address outside node configuration contract")
		}
		port, err := strconv.Atoi(u.Port())
		if err != nil || port < 1 || port > 65535 {
			t.Fatal("accepted invalid port")
		}
		if a, err := netip.ParseAddr(u.Hostname()); err == nil {
			if err := nodeDialControl("tcp", net.JoinHostPort(a.String(), u.Port()), nil); err != nil {
				t.Fatal("configuration checks accepted an address that dial policy denies")
			}
		} else {
			host := strings.ToLower(u.Hostname())
			if !strings.HasSuffix(host, ".local") && !strings.HasSuffix(host, ".lan") && !strings.HasSuffix(host, ".internal") && !strings.HasSuffix(host, ".ts.net") {
				t.Fatal("accepted non-local hostname")
			}
		}
	})
}
