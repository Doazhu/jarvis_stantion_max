package main

import (
	"bytes"
	"context"
	"jarvis-router/internal/volume"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
)

var (
	reResume = regexp.MustCompile(`продолжи|возобнови`)
	reStatus = regexp.MustCompile(`что\s+играет|что\s+за\s+трек|что\s+звучит|статус`)
	reVolume = regexp.MustCompile(`громкость`)
)

func (a *App) localExec(w http.ResponseWriter, r *http.Request, user string, stream bool) {
	start := time.Now()
	reply, handled := runSpotifyTVAlias(r.Context(), user)
	if !handled {
		reply, handled = runLocalCommand(r.Context(), strings.ToLower(user))
	}
	if !handled {
		reply = "Не распознал локальную команду."
	}
	a.recordRoute(start, "local_exec", "local", reply, 0, 0, false)
	writeReply(w, stream, "local", modelResult{Text: reply})
}

func runLocalCommand(ctx context.Context, text string) (string, bool) {
	if reVolume.MatchString(text) {
		return "", false
	}
	spotify := librespotAlive()
	switch {
	case reResume.MatchString(text):
		if spotify {
			return smooth.Around(ctx, volume.Starting, func() string {
				signalSpotify(syscall.SIGCONT)
				return "Продолжаю Spotify."
			}), true
		}
		if mediaDaemon("resume") {
			return "Продолжаю.", true
		}
		return "Продолжаю.", true
	case reStatus.MatchString(text):
		switch spotifyState() {
		case "not_running":
			return "Spotify сейчас не запущен.", true
		case "paused":
			return "Spotify на паузе. Скажи «продолжи», чтобы включить.", true
		default:
			return "Spotify играет. Название трека я пока не вижу.", true
		}
	}
	return "", false
}

func mediaDaemon(cmd string) bool {
	conn, err := net.DialTimeout("tcp", "127.0.0.1:4545", 2*time.Second)
	if err != nil {
		return false
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(3 * time.Second))
	if _, err := conn.Write([]byte(cmd + "\n")); err != nil {
		return false
	}
	buf := make([]byte, 256)
	n, _ := conn.Read(buf)
	return n > 0
}

var procDir = "/proc"

type process struct {
	pid, parent int
	name        string
	state       byte
}

func processes() []process {
	entries, err := os.ReadDir(procDir)
	if err != nil {
		return nil
	}
	var list []process
	for _, entry := range entries {
		pid, err := strconv.Atoi(entry.Name())
		if err != nil || pid < 2 {
			continue
		}
		b, err := os.ReadFile(filepath.Join(procDir, entry.Name(), "stat"))
		if err != nil {
			continue
		}
		left, right := bytes.IndexByte(b, '('), bytes.LastIndexByte(b, ')')
		if left < 0 || right < left {
			continue
		}
		fields := strings.Fields(string(b[right+1:]))
		if len(fields) < 2 {
			continue
		}
		parent, err := strconv.Atoi(fields[1])
		if err != nil {
			continue
		}
		list = append(list, process{pid, parent, string(b[left+1 : right]), fields[0][0]})
	}
	return list
}

func spotifyProcesses() []process {
	var list []process
	for _, p := range processes() {
		if p.name == "librespot" {
			list = append(list, p)
		}
	}
	return list
}

func librespotAlive() bool {
	return len(spotifyProcesses()) > 0
}

func spotifyState() string {
	list := spotifyProcesses()
	if len(list) == 0 {
		return "not_running"
	}
	for _, p := range list {
		if p.state == 'T' {
			return "paused"
		}
	}
	return "playing"
}

func spotifyTargets() []int {
	list := processes()
	var pids []int
	for _, p := range list {
		if p.name != "librespot" {
			continue
		}
		pids = append(pids, p.pid)
		for _, child := range list {
			if child.parent == p.pid && child.name != "librespot" {
				pids = append(pids, child.pid)
			}
		}
	}
	return pids
}

func signalSpotify(sig syscall.Signal) {
	for _, pid := range spotifyTargets() {
		syscall.Kill(pid, sig)
	}
}
