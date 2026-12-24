package main

import (
	"fmt"
	"net"
	"net/http"
	"os/exec"
	"regexp"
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
		reply, handled = runLocalCommand(strings.ToLower(user))
	}
	if !handled {
		reply = "Не распознал локальную команду."
	}
	a.recordRoute(start, "local_exec", "local", reply, 0, 0, false)
	writeReply(w, stream, "local", modelResult{Text: reply})
}

func runLocalCommand(text string) (string, bool) {
	if reVolume.MatchString(text) {
		return "", false
	}
	spotify := librespotAlive()
	switch {
	case reResume.MatchString(text):
		if spotify {
			signalSpotify(syscall.SIGCONT)
			return "Продолжаю Spotify.", true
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

func spotifyPIDs() []int {
	out, err := exec.Command("sh", "-c", "pgrep -x librespot 2>/dev/null").Output()
	if err != nil || strings.TrimSpace(string(out)) == "" {
		return nil
	}
	var pids []int
	for _, line := range strings.Fields(string(out)) {
		var pid int
		if _, err := fmt.Sscanf(line, "%d", &pid); err == nil {
			pids = append(pids, pid)
		}
	}
	return pids
}

func librespotAlive() bool {
	return spotifyPIDs() != nil
}

func spotifyState() string {
	if !librespotAlive() {
		return "not_running"
	}
	for _, pid := range spotifyPIDs() {
		out, err := exec.Command("sh", "-c", fmt.Sprintf("grep -m1 State /proc/%d/status 2>/dev/null", pid)).Output()
		if err == nil && strings.Contains(string(out), "T (stopped)") {
			return "paused"
		}
	}
	return "playing"
}

func signalSpotify(sig syscall.Signal) {
	for _, pid := range spotifyPIDs() {
		syscall.Kill(pid, sig)
		children, _ := exec.Command("sh", "-c", fmt.Sprintf("pgrep -P %d 2>/dev/null", pid)).Output()
		for _, line := range strings.Fields(string(children)) {
			var cpid int
			if _, err := fmt.Sscanf(line, "%d", &cpid); err == nil {
				syscall.Kill(cpid, sig)
			}
		}
	}
}
