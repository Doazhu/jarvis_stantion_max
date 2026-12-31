package main

import (
	"encoding/hex"
	"encoding/json"
	"os"
	"syscall"
)

// The factory 03 loop is 218362 bytes, larger than the 164 KiB wire
// limit for a whole browser program. This limit is local to pinned GIFs.
const maxListeningGIF = 256 << 10

// Provisioned locally, never over HTTP. The three stock files and their
// hashes are immutable. Current + Pending also recognize a partial update
// after power loss without trusting arbitrary new firmware resources.
type listeningHashes [len(listeningParts)]string
type listeningManifest struct {
	UID     uint32          `json:"uid"`
	GID     uint32          `json:"gid"`
	Label   string          `json:"label"`
	Stock   listeningHashes `json:"stock"`
	Current listeningHashes `json:"current"`
	Pending listeningHashes `json:"pending"`
}

func (h listeningHashes) valid() bool {
	for _, digest := range h {
		if _, err := hex.DecodeString(digest); len(digest) != 64 || err != nil {
			return false
		}
	}
	return true
}

type listeningStore struct {
	dir   string
	sdk   string
	label func(*os.File, string, bool) error
}

func (s *listeningStore) state() (listeningManifest, error) {
	var m listeningManifest
	if !privateDir(s.dir) {
		return m, errPerm
	}
	b, err := safeRead(s.dir+"/state.json", 4096, 0600)
	if err != nil {
		return m, err
	}
	if !requireExact(b, &m) || m.Label == "" || !m.Stock.valid() || !m.Current.valid() ||
		(m.Pending != (listeningHashes{}) && !m.Pending.valid()) {
		return m, errInvalid
	}
	return m, nil
}

func (s *listeningStore) save(m listeningManifest) error {
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	return atomicFile(s.dir+"/state.json", b)
}

func (m listeningManifest) directory(info os.FileInfo, part string) bool {
	if !info.IsDir() {
		return false
	}
	st := info.Sys().(*syscall.Stat_t)
	// Android creates the app's "files" directory with group write access.
	return st.Uid == m.UID && st.Gid == m.GID && info.Mode().Perm()&0002 == 0 &&
		(part == "files" || info.Mode().Perm()&0020 == 0)
}

func (s *listeningStore) open(m listeningManifest) (*os.Root, error) {
	// Walk fixed components, reject symlinks, pin the resulting directory.
	r, err := os.OpenRoot(s.sdk)
	if err != nil {
		return nil, err
	}
	for _, part := range []string{"com.yandex.io.sdk", "files", "system", "frontal_animation", "25x16", "oknix"} {
		info, e := r.Lstat(part)
		if e != nil || !m.directory(info, part) {
			r.Close()
			if e != nil {
				return nil, e
			}
			return nil, errPerm
		}
		child, e := r.OpenRoot(part)
		r.Close()
		if e != nil {
			return nil, e
		}
		pinned, e := child.Stat(".")
		if e != nil || !os.SameFile(info, pinned) {
			child.Close()
			return nil, errConflict
		}
		r = child
	}
	return r, nil
}

type listeningFile struct {
	info os.FileInfo
	data []byte
	hash string
}

func (s *listeningStore) read(r *os.Root, name string, m listeningManifest) (listeningFile, error) {
	var v listeningFile
	path, err := r.Lstat(name)
	if err != nil {
		return v, err
	}
	if !path.Mode().IsRegular() {
		return v, errPerm
	}
	f, err := r.OpenFile(name, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return v, err
	}
	defer f.Close()
	i, err := f.Stat()
	if err != nil || !os.SameFile(path, i) || !i.Mode().IsRegular() || i.Mode().Perm() != 0600 || i.Size() < 1 || i.Size() > maxListeningGIF {
		return v, errPerm
	}
	st := i.Sys().(*syscall.Stat_t)
	if st.Uid != m.UID || st.Gid != m.GID || st.Nlink != 1 || s.label(f, m.Label, false) != nil {
		return v, errPerm
	}
	b, err := readLimit(f, maxListeningGIF)
	if err != nil || int64(len(b)) != i.Size() {
		return v, errConflict
	}
	return listeningFile{i, b, sum(b)}, nil
}

// Make a fully attributed file in the pinned directory. Only replace a
// verified predecessor, never edit an inode that the SDK may be reading.
func (s *listeningStore) replace(r *os.Root, name string, m listeningManifest, from listeningFile, to []byte) error {
	tmp := ".jc-listen-" + nonce()
	f, err := r.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY|syscall.O_NOFOLLOW, 0600)
	if err != nil {
		return err
	}
	defer r.Remove(tmp)
	defer f.Close()
	if _, err = f.Write(to); err != nil {
		return err
	}
	if err = f.Chown(int(m.UID), int(m.GID)); err != nil {
		return err
	}
	if err = f.Chmod(0600); err != nil {
		return err
	}
	if err = s.label(f, m.Label, true); err != nil {
		return err
	}
	stamp := syscall.NsecToTimeval(from.info.ModTime().UnixNano())
	if err = syscall.Futimes(int(f.Fd()), []syscall.Timeval{stamp, stamp}); err != nil {
		return err
	}
	if err = f.Sync(); err != nil {
		return err
	}
	check, err := s.read(r, tmp, m)
	info, statErr := f.Stat()
	if err != nil || statErr != nil || !os.SameFile(info, check.info) || check.hash != sum(to) {
		return errConflict
	}
	before, err := s.read(r, name, m)
	if err != nil || before.hash != from.hash || !os.SameFile(from.info, before.info) {
		return errConflict
	}
	return r.Rename(tmp, name)
}

func (s *listeningStore) sync(images listeningImages) error {
	m, err := s.state()
	if err != nil {
		return err
	}
	r, err := s.open(m)
	if err != nil {
		return err
	}
	defer r.Close()
	var before [len(listeningParts)]listeningFile
	var have, want listeningHashes
	stock := images[0] == nil
	for i, part := range listeningParts {
		orig, e := safeRead(s.dir+"/"+part.name, maxListeningGIF, 0600)
		if e != nil || sum(orig) != m.Stock[i] {
			return errConflict
		}
		if (images[i] == nil) != stock {
			return errInvalid
		}
		if stock {
			images[i] = orig
		}
		if len(images[i]) == 0 || len(images[i]) > maxListeningGIF {
			return errInvalid
		}
		want[i] = sum(images[i])
		before[i], e = s.read(r, part.name, m)
		if e != nil {
			return e
		}
		have[i] = before[i].hash
		if have[i] != m.Stock[i] && have[i] != m.Current[i] && have[i] != m.Pending[i] {
			return errConflict
		}
	}
	if have == want && m.Current == want && m.Pending == (listeningHashes{}) {
		return nil
	}
	if have != want {
		m.Current, m.Pending = have, want
		if err = s.save(m); err != nil {
			return err
		}
		for i, part := range listeningParts {
			if have[i] == want[i] {
				continue
			}
			if err = s.replace(r, part.name, m, before[i], images[i]); err != nil {
				break
			}
		}
		for i, part := range listeningParts {
			got, e := s.read(r, part.name, m)
			if e != nil || got.hash != want[i] {
				err = errConflict
				break
			}
		}
		if err != nil {
			// Restore only files still matching this transaction. The journal
			// stays valid even if a failing disk also prevents rollback.
			for i, part := range listeningParts {
				if have[i] == want[i] {
					continue
				}
				if v, e := s.read(r, part.name, m); e == nil && v.hash == want[i] {
					_ = s.replace(r, part.name, m, v, before[i].data)
				}
			}
			return err
		}
	}
	d, err := r.Open(".")
	if err != nil {
		return err
	}
	defer d.Close()
	if err = d.Sync(); err != nil {
		return err
	}
	m.Current, m.Pending = want, listeningHashes{}
	return s.save(m)
}
