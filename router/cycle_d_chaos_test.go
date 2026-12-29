package main

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

type cycleDReplyGate struct {
	http.ResponseWriter
	ctx  context.Context
	sent bool
}

func (w *cycleDReplyGate) Write(p []byte) (int, error) {
	if w.sent {
		<-w.ctx.Done()
		return 0, w.ctx.Err()
	}
	n, err := w.ResponseWriter.Write(p)
	w.ResponseWriter.(http.Flusher).Flush()
	w.sent = true
	return n, err
}

func TestCycleDRouterProcessRestart(t *testing.T) {
	switch mode := os.Getenv("CYCLE_D_ROUTER_CHILD"); mode {
	case "hold", "normal":
		f := os.NewFile(3, "cycle-d-listener")
		ln, err := net.FileListener(f)
		_ = f.Close()
		if err != nil {
			t.Fatal(err)
		}
		defer ln.Close()
		mux := (&App{}).mux()
		err = http.Serve(ln, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if mode == "hold" {
				w = &cycleDReplyGate{ResponseWriter: w, ctx: r.Context()}
			}
			mux.ServeHTTP(w, r)
		}))
		t.Fatal(err)
	}

	start := func(addr *net.TCPAddr, mode string) (string, func()) {
		t.Helper()
		ln, err := net.ListenTCP("tcp4", addr)
		if err != nil {
			t.Fatal(err)
		}
		defer ln.Close()
		f, err := ln.File()
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestCycleDRouterProcessRestart$", "-test.timeout=5s")
		cmd.Env = append(os.Environ(), "CYCLE_D_ROUTER_CHILD="+mode)
		cmd.ExtraFiles = []*os.File{f}
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		stop := func() {
			if cmd.ProcessState == nil {
				_ = cmd.Process.Kill()
				_ = cmd.Wait()
			}
		}
		t.Cleanup(stop)
		return ln.Addr().String(), stop
	}
	transport := &http.Transport{DisableKeepAlives: true}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 2 * time.Second}
	request := func(addr string) *http.Response {
		t.Helper()
		body := `{"stream":true,"messages":[{"role":"system","content":"JARVIS_CLASSIFIER"},{"role":"user","content":"QA"}]}`
		r, err := client.Post("http://"+addr+"/v1/chat/completions", "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = r.Body.Close() })
		if r.StatusCode != http.StatusOK || r.Header.Get("Content-Type") != "text/event-stream" {
			t.Fatal("expected SSE response", r.StatusCode)
		}
		return r
	}
	address, stop := start(&net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)}, "hold")
	listenerAddr, err := net.ResolveTCPAddr("tcp4", address)
	if err != nil {
		t.Fatal(err)
	}
	body := request(address).Body
	r := bufio.NewReader(body)
	line, err := r.ReadString('\n')
	if err != nil || !strings.HasPrefix(line, "data: {") {
		t.Fatal("first SSE event missing", err)
	}
	killedAt := time.Now()
	stop()
	if rest, err := io.ReadAll(r); !errors.Is(err, io.ErrUnexpectedEOF) || strings.Contains(string(rest), "[DONE]") {
		t.Fatal("interrupted reply looked complete", err)
	}
	_ = body.Close()
	interrupted := time.Since(killedAt)
	addr, _ := start(listenerAddr, "normal")
	if rest, err := io.ReadAll(request(addr).Body); err != nil || !strings.HasSuffix(string(rest), "data: [DONE]\n\n") {
		t.Fatal("replacement router did not finish reply", err)
	}
	t.Logf("router_kill_to_eof_us=%d router_kill_to_complete_us=%d", interrupted.Microseconds(), time.Since(killedAt).Microseconds())
}
