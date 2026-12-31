package main

import (
	"bytes"
	"os"
	"strconv"
	"syscall"
)

func init() {
	listeningLabel = func(f *os.File, label string, set bool) error {
		// Work with the open file descriptor, not an app-controlled path.
		path := "/proc/self/fd/" + strconv.Itoa(int(f.Fd()))
		const key = "security.selinux"
		var buf [256]byte
		n, err := syscall.Getxattr(path, key, buf[:])
		if err != nil {
			return err
		}
		if string(bytes.TrimSuffix(buf[:n], []byte{0})) == label {
			return nil
		}
		if !set {
			return errPerm
		}
		return syscall.Setxattr(path, key, append([]byte(label), 0), 0)
	}
}
