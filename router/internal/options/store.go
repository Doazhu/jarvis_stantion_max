package options

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"sync"
	"syscall"
)

var errUnsafe = errors.New("unsafe_options_path")

func secure(i os.FileInfo, dir bool) bool {
	if i == nil {
		return false
	}
	st, ok := i.Sys().(*syscall.Stat_t)
	if !ok || int(st.Uid) != os.Geteuid() || i.Mode()&(os.ModeSetuid|os.ModeSetgid|os.ModeSticky) != 0 {
		return false
	}
	if dir {
		return i.IsDir() && i.Mode().Perm() == 0700
	}
	return i.Mode().IsRegular() && i.Mode().Perm() == 0600 && st.Nlink == 1 && i.Size() <= MaxBytes
}

func openDir(path string) (*os.Root, error) {
	before, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !secure(before, true) {
		return nil, errUnsafe
	}
	root, err := os.OpenRoot(path)
	if err != nil {
		return nil, err
	}
	match, err := root.Stat(".")
	if err != nil || !secure(match, true) || !os.SameFile(before, match) {
		root.Close()
		return nil, errUnsafe
	}
	return root, nil
}

func read(root *os.Root) ([]byte, error) {
	before, e := root.Lstat(Name)
	if e != nil {
		return nil, e
	}
	if !secure(before, false) {
		return nil, errUnsafe
	}
	f, e := root.OpenFile(Name, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	got, e := f.Stat()
	if e != nil || !secure(got, false) || !os.SameFile(before, got) {
		return nil, errUnsafe
	}
	b, e := io.ReadAll(io.LimitReader(f, MaxBytes+1))
	if e != nil {
		return nil, e
	}
	after, e := f.Stat()
	if e != nil || !secure(after, false) || !got.ModTime().Equal(after.ModTime()) || got.Size() != int64(len(b)) || after.Size() != got.Size() {
		return nil, errUnsafe
	}
	return b, nil
}

// Save writes exactly the validated input. The destination directory and name
// are fixed by the caller, never by data in the policy. A failed fsync on the
// directory is reported even though the new name may already be visible.
func Save(dir string, b []byte, scope Scope) error {
	return save(dir, b, scope, nil)
}
func save(dir string, b []byte, scope Scope, expected []byte) error {
	if _, e := Parse(b, scope); e != nil {
		return e
	}
	root, e := openDir(dir)
	if e != nil {
		return e
	}
	defer root.Close()
	d, e := root.Open(".")
	if e != nil {
		return e
	}
	defer d.Close()
	if e = syscall.Flock(int(d.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); e != nil {
		return e
	}
	defer syscall.Flock(int(d.Fd()), syscall.LOCK_UN)
	i, e := root.Lstat(Name)
	if e == nil && !secure(i, false) {
		return errUnsafe
	}
	if e != nil && !errors.Is(e, os.ErrNotExist) {
		return e
	}
	if expected != nil {
		current, err := read(root)
		if err != nil || !bytes.Equal(expected, current) {
			return errors.New("options_changed")
		}
		if bytes.Equal(current, b) {
			return nil
		}
	}
	temp := fmt.Sprintf(".%s.%016x.tmp", Name, rand.Uint64())
	f, e := root.OpenFile(temp, os.O_CREATE|os.O_EXCL|os.O_WRONLY|syscall.O_NOFOLLOW, 0600)
	if e != nil {
		return e
	}
	renamed := false
	defer func() {
		if !renamed {
			root.Remove(temp)
		}
	}()
	if e = f.Chmod(0600); e == nil {
		_, e = f.Write(b)
	}
	if e == nil {
		e = f.Sync()
	}
	if x := f.Close(); e == nil {
		e = x
	}
	if e != nil {
		return e
	}
	if e = root.Rename(temp, Name); e != nil {
		return e
	}
	renamed = true
	return d.Sync()
}

// A snapshot is immutable to callers. Reading <=16 KiB once per ordinary
// request also notices same-length edits and preserved mtimes. No poller.
type Store struct {
	mu    sync.Mutex
	dir   string
	scope Scope
	good  []byte
	last  Config
}

func New(dir string, scope Scope) *Store { return &Store{dir: dir, scope: scope} }
func (s *Store) Load() (Config, error) {
	if s == nil {
		return Config{}, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.loadLocked()
}
func (s *Store) Snapshot() (Config, string, error) {
	if s == nil {
		return Config{}, "", errUnsafe
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	c, e := s.loadLocked()
	if e != nil {
		return c, "", e
	}
	return c, fmt.Sprintf("%x", sha256.Sum256(s.good)), nil
}
func (s *Store) loadLocked() (Config, error) {
	dir, e := openDir(s.dir)
	if e != nil {
		return s.last, e
	}
	defer dir.Close()
	b, e := read(dir)
	if e != nil {
		return s.last, e
	}
	if len(s.good) > 0 && bytes.Equal(b, s.good) {
		return s.last, nil
	}
	next, e := Parse(b, s.scope)
	if e != nil {
		return s.last, e
	}
	s.good, s.last = b, next
	return next, nil
}
