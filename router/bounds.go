package main

import (
	"errors"
	"io"
	"log"
	"os"
	"path/filepath"
	"syscall"
)

const metricsLimit int64 = 2 << 20
const routerLogLimit int64 = 1 << 20

var errLogPath = errors.New("unusable local log")

func ownedFile(i os.FileInfo) bool {
	s, ok := i.Sys().(*syscall.Stat_t)
	return ok && i.Mode().IsRegular() && i.Mode().Perm()&0077 == 0 && s.Nlink == 1 && int(s.Uid) == os.Geteuid()
}
func safeLog(path string, flags int) (*os.File, error) {
	f, e := os.OpenFile(path, flags|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0600)
	if e != nil {
		return nil, e
	}
	i, e := f.Stat()
	if e != nil || !ownedFile(i) {
		f.Close()
		return nil, errLogPath
	}
	return f, nil
}

// Even on the first launch after upgrading, do not read an unbounded history.
func tailFile(path string, limit int64) ([]byte, error) {
	f, e := safeLog(path, os.O_RDONLY)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	i, e := f.Stat()
	if e != nil {
		return nil, e
	}
	if i.Size() > limit {
		if _, e = f.Seek(-limit, io.SeekEnd); e != nil {
			return nil, e
		}
	}
	return io.ReadAll(io.LimitReader(f, limit))
}

// Called under the metrics or log.Logger lock. Only roll over the two
// router-owned files; no readers or writers for bridge or wakeword logs.
func boundedAppend(path string, data []byte, limit int64) error {
	if int64(len(data)) > limit {
		return errLogPath
	}
	const flags = os.O_CREATE | os.O_APPEND | os.O_WRONLY
	f, e := safeLog(path, flags)
	if e != nil {
		return e
	}
	i, e := f.Stat()
	if e != nil {
		f.Close()
		return e
	}
	if i.Size()+int64(len(data)) > limit {
		f.Close()
		prev := path + ".previous"
		if pi, err := os.Lstat(prev); err == nil {
			if !ownedFile(pi) {
				return errLogPath
			}
		} else if !os.IsNotExist(err) {
			return err
		}
		li, err := os.Lstat(path)
		if err != nil || !os.SameFile(li, i) {
			return errLogPath
		}
		if err = os.Rename(path, prev); err != nil {
			return err
		}
		f, e = safeLog(path, flags|os.O_EXCL)
		if e != nil {
			return e
		}
	}
	defer f.Close()
	_, e = f.Write(data)
	return e
}

type fileWriter string

func (w fileWriter) Write(b []byte) (int, error) {
	if e := boundedAppend(string(w), b, routerLogLimit); e != nil {
		return 0, e
	}
	return len(b), nil
}
func useBoundedLog(dir string) {
	// Keep the command-line and test logging paths unchanged.
	path := filepath.Join(dir, "router.log")
	si, e := os.Stderr.Stat()
	if e != nil {
		return
	}
	fi, e := os.Lstat(path)
	if e == nil && ownedFile(fi) && os.SameFile(si, fi) {
		log.SetOutput(fileWriter(path))
	}
}
