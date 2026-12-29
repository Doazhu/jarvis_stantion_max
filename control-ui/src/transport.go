package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/binary"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"net"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"
)

var stationIP = "192.0.2.10"
var adbForward = "127.0.0.1:18097:127.0.0.1:18097"

func identity(d, role string) error {
	if _, e := os.Lstat(d + "/identity"); !os.IsNotExist(e) {
		return errPerm
	}
	pub, priv, e := ed25519.GenerateKey(rand.Reader)
	if e != nil {
		return e
	}
	now := time.Now()
	tmpl := &x509.Certificate{SerialNumber: new(big.Int).SetBytes(entropy(16)), Subject: pkix.Name{CommonName: role + ".internal"}, DNSNames: []string{role + ".internal"}, NotBefore: now.Add(-24 * time.Hour), NotAfter: now.AddDate(5, 0, 0), BasicConstraintsValid: true, KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth, x509.ExtKeyUsageServerAuth}}
	b, e := x509.CreateCertificate(rand.Reader, tmpl, tmpl, pub, priv)
	if e != nil {
		return e
	}
	pk, e := x509.MarshalPKCS8PrivateKey(priv)
	if e != nil {
		return e
	}
	if e = atomicFile(d+"/identity", pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: pk})); e != nil {
		return e
	}
	return atomicFile(d+"/public.pem", pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: b}))
}
func other(role string) string {
	if role == "hub" {
		return "station.internal"
	}
	return "hub.internal"
}
func pair(d, role string) error {
	if _, e := os.Lstat(d + "/peer.pem"); !os.IsNotExist(e) {
		return errPerm
	}
	b, e := readLimit(os.Stdin, 3072)
	if e != nil {
		return e
	}
	p, tail := pem.Decode(b)
	if p == nil || p.Type != "CERTIFICATE" || len(tail) > 0 {
		return errInvalid
	}
	c, e := x509.ParseCertificate(p.Bytes)
	if e != nil || c.IsCA || c.VerifyHostname(other(role)) != nil {
		return errInvalid
	}
	return atomicFile(d+"/peer.pem", b)
}
func transportTLS(d, role string) (*tls.Config, error) {
	b, e := safeRead(d+"/public.pem", 3072, 0600)
	if e != nil {
		return nil, e
	}
	pk, e := safeRead(d+"/identity", 3072, 0600)
	if e != nil {
		return nil, e
	}
	cert, e := tls.X509KeyPair(b, pk)
	clear(pk)
	if e != nil {
		return nil, e
	}
	raw, e := safeRead(d+"/peer.pem", 3072, 0600)
	if e != nil {
		return nil, e
	}
	p, _ := pem.Decode(raw)
	if p == nil {
		return nil, errInvalid
	}
	peer, e := x509.ParseCertificate(p.Bytes)
	if e != nil || peer.VerifyHostname(other(role)) != nil {
		return nil, errInvalid
	}
	pool := x509.NewCertPool()
	pool.AddCert(peer)
	cfg := &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS13, RootCAs: pool, ClientCAs: pool, SessionTicketsDisabled: true,
		VerifyConnection: func(conn tls.ConnectionState) error {
			if len(conn.PeerCertificates) != 1 || !conn.PeerCertificates[0].Equal(peer) {
				return errPerm
			}
			return nil
		}}
	if role == "hub" {
		cfg.ClientAuth = tls.RequireAndVerifyClientCert
	} else {
		cfg.ServerName = other(role)
	}
	return cfg, nil
}

type Link struct {
	mu   sync.Mutex
	wire net.Conn
}

func (l *Link) listen(ctx context.Context, cfg *tls.Config) error {
	s, e := net.Listen("tcp4", wireAddr)
	if e != nil {
		return e
	}
	go func() {
		<-ctx.Done()
		s.Close()
		l.mu.Lock()
		defer l.mu.Unlock()
		if l.wire != nil {
			l.wire.Close()
		}
	}()
	go func() {
		for {
			c, e := s.Accept()
			if e != nil {
				return
			}
			t := tls.Server(c, cfg)
			t.SetDeadline(time.Now().Add(3 * time.Second))
			if e = t.HandshakeContext(ctx); e != nil {
				c.Close()
				continue
			}
			t.SetDeadline(time.Time{})
			l.mu.Lock()
			if l.wire != nil {
				l.wire.Close()
			}
			l.wire = t
			l.mu.Unlock()
		}
	}()
	return nil
}
func transfer(c net.Conn, v any) error {
	b, e := json.Marshal(v)
	if e != nil || len(b) > 2400<<10 {
		return errInvalid
	}
	var header [4]byte
	binary.BigEndian.PutUint32(header[:], uint32(len(b)))
	if _, e = c.Write(header[:]); e == nil {
		_, e = c.Write(b)
	}
	return e
}
func receive(c net.Conn, v any, limit int) error {
	var h [4]byte
	if _, e := io.ReadFull(c, h[:]); e != nil {
		return e
	}
	n := int(binary.BigEndian.Uint32(h[:]))
	if n == 0 || n > limit {
		return errInvalid
	}
	b := make([]byte, n)
	if _, e := io.ReadFull(c, b); e != nil {
		return e
	}
	if e := json.Unmarshal(b, v); e != nil {
		return errInvalid
	}
	return nil
}
func (l *Link) Call(q Request) Reply {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !allowed(q) {
		return outcome(errLimits)
	}
	c := l.wire
	if c == nil {
		return outcome(errUnavailable)
	}
	budget := 10 * time.Second
	if mutating(q.Op) {
		budget = 54 * time.Second
	}
	c.SetDeadline(time.Now().Add(budget))
	var r Reply
	if transfer(c, q) != nil || receive(c, &r, 2400<<10) != nil {
		c.Close()
		l.wire = nil
		if mutating(q.Op) {
			return fail("Связь прервалась. Проверьте текущее состояние перед повтором")
		}
		return outcome(errUnavailable)
	}
	c.SetDeadline(time.Time{})
	return r
}
func stationLoop(ctx context.Context, cfg *tls.Config, fn Invoke, disconnected func()) {
	pause := time.Second
	for ctx.Err() == nil {
		d := tls.Dialer{NetDialer: &net.Dialer{Timeout: 4 * time.Second}, Config: cfg}
		c, e := d.DialContext(ctx, "tcp4", wireAddr)
		if e == nil {
			pause = time.Second
			stop := context.AfterFunc(ctx, func() { c.Close() })
			for ctx.Err() == nil {
				var q Request
				if receive(c, &q, maxInput) != nil {
					break
				}
				var r Reply
				if !allowed(q) {
					r = outcome(errLimits)
				} else {
					r = fn(q)
				}
				c.SetWriteDeadline(time.Now().Add(12 * time.Second))
				if transfer(c, r) != nil {
					break
				}
			}
			stop()
			c.Close()
			disconnected()
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(pause):
		}
		pause = min(pause*2, 30*time.Second)
	}
}
func envHub() []string {
	return []string{"PATH=" + prefix + "/bin:/system/bin", "HOME=" + home, "PREFIX=" + prefix, "TMPDIR=" + prefix + "/tmp", "LANG=C.UTF-8", "ANDROID_ROOT=/system", "ANDROID_DATA=/data", "TERM=dumb"}
}
func tunnel(ctx context.Context, d string) {
	if ip := net.ParseIP(stationIP); ip == nil || ip.To4() == nil || !ip.IsPrivate() {
		return
	}
	pause := time.Second
	for ctx.Err() == nil {
		t := time.Now()
		cmd := exec.CommandContext(ctx, prefix+"/bin/ssh", "-F", "/dev/null", "-NT", "-p", "2222", "-i", home+"/.ssh/id_ha_station",
			"-o", "UserKnownHostsFile="+home+"/.ssh/known_hosts_ha_station", "-o", "BatchMode=yes", "-o", "IdentitiesOnly=yes", "-o", "StrictHostKeyChecking=yes", "-o", "UpdateHostKeys=no", "-o", "ServerAliveInterval=15", "-o", "ServerAliveCountMax=3", "-o", "ExitOnForwardFailure=yes", "-o", "Compression=no", "-o", "ConnectTimeout=6", "-o", "LogLevel=ERROR", "-R", adbForward, "root@"+stationIP)
		cmd.Env = envHub()
		cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
		cmd.WaitDelay = 2 * time.Second
		if cmd.Start() == nil {
			atomicFile(d+"/tunnel.pid", []byte(fmt.Sprint(cmd.Process.Pid)))
			cmd.Wait()
			os.Remove(d + "/tunnel.pid")
		}
		if time.Since(t) > time.Minute {
			pause = time.Second
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(pause):
		}
		pause = min(2*pause, 60*time.Second)
	}
}
func checkInstall(d, role string) error {
	if _, e := transportTLS(d, role); e != nil {
		return e
	}
	n := newNode(d, role)
	if role == "station" {
		for _, k := range []string{"options", "persona-core", "persona-primary", "persona-advanced", "rules", "external", "policy", "language"} {
			a, e := n.store.read(k)
			if e != nil || len(a.Public) == 0 {
				fmt.Println("failed_resource=" + k)
				return errInvalid
			}
			fmt.Printf("schema=%s ok=true\n", k)
		}
		j, e := n.store.read("rules")
		if e != nil {
			return e
		}
		cfg, e := bridgeDoc(j.Full)
		if e != nil {
			return errInvalid
		}
		if e = n.store.validateLive(j.Full); e != nil {
			fmt.Println("failed_bridge=" + outcome(e).Error)
			return e
		}
		return matrixTest(cfg.Routing)
	}
	if _, e := n.store.read("voice"); e != nil {
		return e
	}
	if d, e := n.store.read("nodes"); e != nil {
		return e
	} else if d.Notice != "" {
		return userError(d.Notice)
	}
	if !strings.HasPrefix(piperDir, home+"/") {
		return errInvalid
	}
	fmt.Println("hub_config=ok")
	return nil
}
