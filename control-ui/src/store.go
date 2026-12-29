package main

import (
	"bytes"
	"encoding/json"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"syscall"
	"time"
)

type object = map[string]any
type rawMap = map[string]json.RawMessage
type Store struct {
	dir       string
	files     map[string]string
	apply     func(string, []byte, []byte) error
	validator func([]byte) error
	state     func(string, string, []byte) error
	now       func() time.Time
	ready     func() error
}

func production(d, role string) *Store {
	s := &Store{dir: d + "/backups", now: time.Now}
	if role == "hub" {
		s.files = map[string]string{"voice": piperDir + "/voice.json", "nodes": d + "/nodes.json", "studio": d + "/studio.json", "addons": d + "/addons.json"}
	} else {
		p := jarDir + "/persona/"
		s.files = map[string]string{"persona-core": p + "core_jarvis.md", "persona-primary": p + "primary_core.md", "persona-advanced": p + "advanced_core.md",
			"language": p + "jarvis_state.json", "options": optDir + "/customizations.json", "display": optDir + "/customizations.json", "policy": jarDir + "/router.json", "rules": qbDir + "/config.test.json", "external": qbDir + "/config.test.json", "audio": optDir + "/smooth-audio.json"}
	}
	s.apply = s.applyFile
	s.validator = s.validateEdit
	s.state = s.changeState
	s.ready = panelReady
	return s
}
func resourceName(k string) bool {
	switch k {
	case "voice", "nodes", "studio", "addons", "audio", "display", "options", "language", "policy", "rules", "external", "persona-core", "persona-primary", "persona-advanced":
		return true
	}
	return false
}
func goodDir(dir string) bool {
	i, e := os.Lstat(dir)
	if e != nil || !i.IsDir() || !owned(i) || i.Mode().Perm()&0027 != 0 {
		return false
	}
	if dir == jarDir+"/persona" && !privateDir(jarDir) && !goodDir(jarDir) {
		return false
	}
	return true
}
func safeRead(path string, n int, mode os.FileMode) ([]byte, error) {
	if !goodDir(filepath.Dir(path)) {
		return nil, errPerm
	}
	f, e := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	i, e := f.Stat()
	if e != nil || !i.Mode().IsRegular() || !owned(i) || i.Mode().Perm() != mode || i.Sys().(*syscall.Stat_t).Nlink != 1 || i.Size() > int64(n) {
		return nil, errPerm
	}
	b, e := readLimit(f, n)
	if e != nil || int64(len(b)) != i.Size() {
		return nil, errConflict
	}
	return b, nil
}
func syncDir(dir string) error {
	d, e := os.Open(dir)
	if e != nil {
		return e
	}
	defer d.Close()
	return d.Sync()
}
func atomicFile(path string, content []byte) error {
	dir := filepath.Dir(path)
	if !goodDir(dir) {
		return errPerm
	}
	if i, e := os.Lstat(path); e == nil && (!i.Mode().IsRegular() || i.Mode().Perm() != 0600 || !owned(i) || i.Sys().(*syscall.Stat_t).Nlink != 1) {
		return errPerm
	} else if e != nil && !os.IsNotExist(e) {
		return e
	}
	f, e := os.CreateTemp(dir, ".jc-save-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	if e = f.Chmod(0600); e == nil {
		_, e = f.Write(content)
	}
	if e == nil {
		e = f.Sync()
	}
	if e2 := f.Close(); e == nil {
		e = e2
	}
	if e != nil {
		return e
	}
	if e = os.Rename(f.Name(), path); e != nil {
		return e
	}
	return syncDir(dir)
}

type document struct {
	Full   []byte
	Public json.RawMessage
	Notice string
}
type snapshot struct {
	ID     string `json:"id"`
	Key    string `json:"item"`
	At     int64  `json:"at"`
	Why    string `json:"why"`
	Digest string `json:"hash"`
}

var snapID = regexp.MustCompile(`^[0-9]{19}-[0-9a-f]{12}$`)

func (s *Store) shelf(k string) string {
	if addonKey(k) {
		return s.dir + "-addon"
	}
	return s.dir
}
func (s *Store) snapshots() ([]snapshot, error) {
	items := []snapshot{}
	if !privateDir(s.dir) {
		return nil, errPerm
	}
	for _, dir := range []string{s.dir, s.dir + "-addon"} {
		ds, e := os.ReadDir(dir)
		if dir != s.dir && isMissing(e) {
			continue
		}
		if e != nil {
			return nil, e
		}
		for _, entry := range ds {
			if !entry.IsDir() || !snapID.MatchString(entry.Name()) {
				continue
			}
			b, e := safeRead(filepath.Join(dir, entry.Name(), "meta.json"), 1024, 0600)
			var v snapshot
			if e != nil || !strict(b, &v) || v.ID != entry.Name() || s.files[v.Key] == "" || s.shelf(v.Key) != dir || len(v.Digest) != 64 || strings.Trim(v.Digest, "abcdef0123456789") != "" {
				return nil, errPerm
			}
			switch v.Why {
			case "edit", "reset", "restore", "manual", "mode", "restart", "install", "reload":
			default:
				return nil, errPerm
			}
			items = append(items, v)
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].ID > items[j].ID })
	return items, nil
}
func (s *Store) backup(k, why string, b []byte) (snapshot, error) {
	var snap snapshot
	dir := s.shelf(k)
	if dir != s.dir {
		if e := os.Mkdir(dir, 0700); e != nil && !os.IsExist(e) {
			return snap, e
		}
	}
	if !privateDir(s.dir) || !privateDir(dir) || s.files[k] == "" {
		return snap, errPerm
	}
	now := s.now()
	id := fmt.Sprintf("%019d-%s", now.UnixNano(), nonce()[:12])
	temp := filepath.Join(dir, ".stage-"+id)
	if e := os.Mkdir(temp, 0700); e != nil {
		return snap, e
	}
	defer os.Remove(temp)
	defer os.Remove(temp + "/data")
	defer os.Remove(temp + "/meta.json")
	snap = snapshot{id, k, now.Unix(), why, sum(b)}
	m, _ := json.Marshal(snap)
	if e := atomicFile(temp+"/data", b); e != nil {
		return snap, e
	}
	if e := atomicFile(temp+"/meta.json", m); e != nil {
		return snap, e
	}
	if e := os.Rename(temp, dir+"/"+id); e != nil {
		return snap, e
	}
	if e := syncDir(dir); e != nil {
		return snap, e
	}
	all, e := s.snapshots()
	if e != nil {
		return snap, e
	}
	seen := 0
	for _, v := range all {
		if v.Key != k {
			continue
		}
		seen++
		if seen > 7 && v.ID != id {
			base := dir + "/" + v.ID
			if !privateDir(base) {
				return snap, errPerm
			}
			for _, f := range []string{"/data", "/meta.json", ""} {
				if e = os.Remove(base + f); e != nil {
					return snap, e
				}
			}
		}
	}
	return snap, syncDir(dir)
}
func (s *Store) past(k, id string) ([]byte, error) {
	if s.files[k] == "" {
		return nil, errLimits
	}
	if !snapID.MatchString(id) {
		return nil, errSnap
	}
	all, e := s.snapshots()
	if e != nil {
		return nil, e
	}
	for _, v := range all {
		if v.Key == k && v.ID == id {
			b, e := safeRead(s.shelf(k)+"/"+id+"/data", maxInput, 0600)
			if e != nil || sum(b) != v.Digest {
				return nil, errPerm
			}
			return b, nil
		}
	}
	return nil, errSnap
}
func (s *Store) read(k string) (document, error) {
	if !resourceName(k) || s.files[k] == "" {
		return document{}, errLimits
	}
	b, e := safeRead(s.files[k], maxInput, 0600)
	if k == "nodes" && isMissing(e) {
		b, e = packed(defaultNodes()), nil
	}
	if addonKey(k) && isMissing(e) {
		b, e = addonDefault(k), nil
	}
	if e != nil {
		return document{}, e
	}
	p, e := project(k, b)
	if k == "nodes" && e != nil {
		return document{b, packed(defaultNodes()), outcome(e).Error}, nil
	}
	if addonKey(k) && e != nil {
		if p, x := project(k, addonDefault(k)); x == nil {
			return document{b, p, outcome(e).Error + ". Показаны значения по умолчанию"}, nil
		}
	}
	return document{Full: b, Public: p}, e
}
func (a document) view() object {
	v := object{"rev": sum(a.Full), "value": a.Public}
	if a.Notice != "" {
		v["notice"] = a.Notice
	}
	return v
}
func (s *Store) commit(k string, expected string, input json.RawMessage, why string) (document, error) {
	var empty document
	old, e := s.read(k)
	if e != nil {
		return empty, e
	}
	if expected != sum(old.Full) {
		return empty, errConflict
	}
	var full []byte
	if why == "restore" {
		var id string
		if !strict(input, &id) {
			return empty, errData
		}
		saved, e := s.past(k, id)
		if e != nil {
			return empty, e
		}
		view, e := project(k, saved)
		if e != nil {
			return empty, e
		}
		if k == "language" {
			// Memory entries never leave the node. Keep owner, active projects and mode from the live state.
			var a, past rawMap
			if json.Unmarshal(old.Full, &a) != nil || json.Unmarshal(saved, &past) != nil {
				return empty, errInvalid
			}
			for _, name := range []string{"profanity", "recent_openings", "recent_jokes", "last_addressing"} {
				a[name] = past[name]
			}
			full = packed(a)
		} else if k == "display" {
			if full, e = movePanel(old.Full, saved); e != nil {
				return empty, e
			}
		} else {
			if k == "rules" {
				// A restored eco flag changes selection, never the original rules' ownership.
				var live, target Rules
				if json.Unmarshal(old.Public, &live) != nil || json.Unmarshal(view, &target) != nil || len(live.Items) != len(target.Items) {
					return empty, errInvalid
				}
				live.Eco = target.Eco
				for i, v := range target.Items {
					if live.Items[i].Name != v.Name {
						return empty, errInvalid
					}
					live.Items[i].Regex = v.Regex
				}
				view = packed(live)
			}
			full, e = patch(k, old.Full, view)
			if e != nil {
				return empty, e
			}
		}
	} else if why == "reset" && k == "display" {
		if full, e = movePanel(old.Full, nil); e != nil {
			return empty, e
		}
	} else if why == "reset" && k == "language" {
		var m rawMap
		if json.Unmarshal(old.Full, &m) != nil {
			return empty, errInvalid
		}
		m["recent_openings"] = json.RawMessage("[]")
		m["recent_jokes"] = json.RawMessage("[]")
		m["last_addressing"] = json.RawMessage(`""`)
		full, _ = json.Marshal(m)
	} else {
		full, e = patch(k, old.Full, input)
		if e != nil {
			return empty, e
		}
	}
	candidate, e := project(k, full)
	if e != nil {
		return empty, e
	}
	if k == "rules" || k == "external" {
		if e = s.validator(full); e != nil {
			return empty, e
		}
	}
	var turn *guestTurn
	if k == "options" && (why == "mode" || guestOn(old.Full) != guestOn(full)) {
		if turn, e = s.guestPlan(guestOn(full)); e != nil {
			return empty, e
		}
	}
	if bytes.Equal(old.Full, full) || (k != "display" && k != "nodes" && !addonKey(k) && why != "reset" && why != "restore" && bytes.Equal(old.Public, candidate)) {
		if e = s.turnGuest(turn); e != nil {
			return empty, e
		}
		if turn != nil {
			old.Notice = turn.notice()
		}
		return old, nil
	}
	if k == "display" && hasPanel(full) {
		if e = s.ready(); e != nil {
			return empty, e
		}
	}
	if _, e = s.backup(k, why, old.Full); e != nil {
		return empty, e
	}
	cur, e := s.read(k)
	if e != nil || !bytes.Equal(old.Full, cur.Full) {
		return empty, errConflict
	}
	if k == "language" {
		if e = s.state(why, expected, full); e != nil {
			return empty, e
		}
	} else {
		if e = s.turnGuest(turn); e != nil {
			return empty, e
		}
		if e = s.swap(k, old.Full, full); e != nil {
			if turn != nil && !turn.failed && s.swap("rules", turn.next, turn.old) != nil {
				return empty, userError("Гостевой режим моста не возвращён. Проверьте мост и последний снимок")
			}
			return empty, e
		}
	}
	after, e := s.read(k)
	if e != nil {
		return empty, e
	}
	if k != "language" && !bytes.Equal(after.Full, full) {
		return empty, errConflict
	}
	if k == "language" && !bytes.Equal(after.Public, candidate) {
		return empty, userError("Память обновилась одновременно. Перечитайте настройки")
	}
	if turn != nil {
		after.Notice = turn.notice()
	}
	return after, nil
}
func (s *Store) swap(k string, old, full []byte) error {
	if e := atomicFile(s.files[k], full); e != nil {
		if now, e2 := safeRead(s.files[k], maxInput, 0600); e2 == nil && bytes.Equal(now, full) {
			if atomicFile(s.files[k], old) != nil {
				return userError("Сбой записи и отката. Проверьте устройство")
			}
		}
		return e
	}
	if s.apply(k, old, full) != nil {
		x, e := safeRead(s.files[k], maxInput, 0600)
		if e != nil || !bytes.Equal(full, x) || atomicFile(s.files[k], old) != nil || s.apply(k, full, old) != nil {
			return userError("Применение не подтверждено. Проверьте сервис и последний снимок")
		}
		return userError("Сервис не подтвердил изменение. Возвращены прежние настройки")
	}
	return nil
}

type guestTurn struct {
	old, next      []byte
	strict, failed bool
}

func (t *guestTurn) notice() string {
	if !t.failed {
		return ""
	}
	return "Режим изменён только в роутере. Мост не переключён: он остановлен, другой сборки или не подтвердил изменение. Когда мост заработает, выберите режим ещё раз"
}
func (s *Store) guestPlan(guest bool) (*guestTurn, error) {
	old, e := safeRead(s.files["rules"], maxInput, 0600)
	if e != nil {
		return &guestTurn{failed: true}, nil
	}
	next, enabled, e := followGuest(old, guest)
	if e != nil {
		return &guestTurn{failed: true}, nil
	}
	if next == nil {
		return nil, nil
	}
	if e = s.validator(next); e != nil {
		if enabled {
			return nil, e
		}
		return &guestTurn{failed: true}, nil
	}
	return &guestTurn{old: old, next: next, strict: enabled}, nil
}
func (s *Store) turnGuest(t *guestTurn) error {
	if t == nil || t.failed {
		return nil
	}
	e := s.sendGuest(t)
	if e != nil && !t.strict {
		t.failed = true
		return nil
	}
	return e
}
func (s *Store) sendGuest(t *guestTurn) error {
	if _, e := s.backup("rules", "mode", t.old); e != nil {
		return e
	}
	now, e := safeRead(s.files["rules"], maxInput, 0600)
	if e != nil || !bytes.Equal(now, t.old) {
		return errConflict
	}
	return s.swap("rules", t.old, t.next)
}
func (n *Node) manage(q Request) Reply {
	k := q.Item
	var r document
	var e error
	switch q.Op {
	case "read":
		r, e = n.store.read(k)
	case "save":
		r, e = n.store.commit(k, q.Rev, q.Data, "edit")
	case "restore":
		r, e = n.store.commit(k, q.Rev, q.Data, "restore")
	case "reset":
		r, e = n.store.commit(k, q.Rev, nil, "reset")
	case "diff":
		var id string
		if !strict(q.Data, &id) {
			return outcome(errData)
		}
		raw, x := n.store.past(k, id)
		if x != nil {
			return outcome(x)
		}
		old, x := project(k, raw)
		if x != nil {
			return outcome(x)
		}
		live, x := n.store.read(k)
		if x != nil {
			return outcome(x)
		}
		return done(object{"before": live.Public, "after": old, "rev": sum(live.Full), "id": id, "hash": sum(raw)})
	default:
		e = errLimits
	}
	if e != nil {
		return outcome(e)
	}
	v := r.view()
	if k == "display" {
		d, _ := displayDoc(r.Full)
		v["configured"], v["notice"] = d.configured, d.notice
	}
	return done(v)
}
func (n *Node) localBackups() Reply {
	ls, e := n.store.snapshots()
	if e != nil {
		return outcome(e)
	}
	return done(ls)
}
func (n *Node) allBackups() Reply {
	rows, e := n.store.snapshots()
	if e != nil {
		return outcome(e)
	}
	r := n.call(Request{Op: "catalog"})
	if !r.OK {
		return r
	}
	var items []snapshot
	if json.Unmarshal(r.Data, &items) != nil {
		return outcome(errInvalid)
	}
	rows = append(rows, items...)
	sort.Slice(rows, func(i, j int) bool { return rows[i].ID > rows[j].ID })
	return done(rows)
}
func (n *Node) snapLocal() Reply {
	var ids []snapshot
	keys := make([]string, 0, len(n.store.files))
	for k := range n.store.files {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		a, e := n.store.read(k)
		if e != nil {
			return outcome(e)
		}
		b, e := n.store.backup(k, "manual", a.Full)
		if e != nil {
			return outcome(e)
		}
		ids = append(ids, b)
	}
	return done(ids)
}
func (n *Node) snapAll(q Request) Reply {
	r := n.call(q)
	if !r.OK {
		return r
	}
	return n.snapLocal()
}
func (n *Node) forget(q Request) Reply {
	v, e := n.store.commit("language", q.Rev, nil, "reset")
	if e != nil {
		return outcome(e)
	}
	return done(v.view())
}
func (n *Node) mode(q Request) Reply {
	k := "options"
	if q.Item == "eco" {
		k = "rules"
	}
	d, e := n.store.read(k)
	if e != nil {
		return outcome(e)
	}
	var m rawMap
	if json.Unmarshal(d.Public, &m) != nil {
		return outcome(errInvalid)
	}
	if k == "rules" {
		var v bool
		if !strict(q.Data, &v) {
			return outcome(errData)
		}
		m["eco"], _ = json.Marshal(v)
	} else {
		var night rawMap
		json.Unmarshal(m["night"], &night)
		night["enabled"], _ = json.Marshal(q.Item == "night")
		m["night"], _ = json.Marshal(night)
		m["guest"], _ = json.Marshal(object{"enabled": q.Item == "guest"})
	}
	b, _ := json.Marshal(m)
	a, e := n.store.commit(k, q.Rev, b, "mode")
	if e != nil {
		return outcome(e)
	}
	return done(a.view())
}
func jsonValid(b []byte) bool { return len(b) > 0 && len(b) <= maxInput && jsontext.Value(b).IsValid() }
func isMissing(e error) bool  { return errors.Is(e, os.ErrNotExist) }
