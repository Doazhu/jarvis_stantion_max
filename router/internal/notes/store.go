package notes

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	_ "github.com/ncruces/go-sqlite3/driver"
)

const (
	KindNote     = "note"
	KindShopping = "shopping"
	KindReminder = "reminder"

	MaxBodyRunes = 300
	MaxListLimit = 20
	MinMaxItems  = 1
	MaxMaxItems  = 5000
)

var (
	ErrInvalidPath  = errors.New("notes_invalid_path")
	ErrInvalidKind  = errors.New("notes_invalid_kind")
	ErrInvalidBody  = errors.New("notes_invalid_body")
	ErrLimitReached = errors.New("notes_limit_reached")
	ErrNotFound     = errors.New("notes_not_found")
)

type Item struct {
	ID        int64
	Kind      string
	Body      string
	DueAt     int64
	CreatedAt int64
}

type Counts struct {
	Notes     int
	Shopping  int
	Reminders int
}

type Store struct {
	mu       sync.Mutex
	db       *sql.DB
	path     string
	maxItems int
	now      func() time.Time
}

func ValidKind(kind string) bool {
	return kind == KindNote || kind == KindShopping || kind == KindReminder
}

func preparePath(path string) (string, error) {
	if path == "" || !filepath.IsAbs(path) || strings.ContainsRune(path, 0) {
		return "", ErrInvalidPath
	}
	clean := filepath.Clean(path)
	if clean != path && clean != strings.TrimRight(path, "/") {
		return "", ErrInvalidPath
	}
	if info, err := os.Lstat(clean); err == nil {
		if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
			return "", ErrInvalidPath
		}
		if err = os.Chmod(clean, 0600); err != nil {
			return "", err
		}
	} else if errors.Is(err, os.ErrNotExist) {
		f, err := os.OpenFile(clean, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
		if err != nil {
			return "", err
		}
		if err = f.Chmod(0600); err != nil {
			f.Close()
			return "", err
		}
		if err = f.Close(); err != nil {
			return "", err
		}
	} else {
		return "", err
	}
	return clean, nil
}

func Open(path string, maxItems int) (*Store, error) {
	if maxItems < MinMaxItems || maxItems > MaxMaxItems {
		return nil, errors.New("notes_invalid_limit")
	}
	clean, err := preparePath(path)
	if err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite3", clean)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	schema := []string{
		"PRAGMA journal_mode=DELETE",
		"PRAGMA busy_timeout=2000",
		"PRAGMA secure_delete=ON",
		"CREATE TABLE IF NOT EXISTS items (id INTEGER PRIMARY KEY AUTOINCREMENT, kind TEXT NOT NULL CHECK(kind IN ('note','shopping','reminder')), body TEXT NOT NULL, due_at INTEGER NOT NULL DEFAULT 0, created_at INTEGER NOT NULL)",
		"CREATE INDEX IF NOT EXISTS idx_items_kind_due ON items(kind, due_at, id)",
	}
	for _, stmt := range schema {
		if _, err = db.Exec(stmt); err != nil {
			db.Close()
			return nil, err
		}
	}
	if err = os.Chmod(clean, 0600); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db: db, path: clean, maxItems: maxItems, now: time.Now}, nil
}

func (s *Store) Close() error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == nil {
		return nil
	}
	err := s.db.Close()
	s.db = nil
	return err
}

func (s *Store) Add(ctx context.Context, kind, body string, dueAt int64) (Item, error) {
	if !ValidKind(kind) {
		return Item{}, ErrInvalidKind
	}
	body = strings.Join(strings.Fields(body), " ")
	if body == "" || utf8.RuneCountInString(body) > MaxBodyRunes {
		return Item{}, ErrInvalidBody
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == nil {
		return Item{}, sql.ErrConnDone
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Item{}, err
	}
	defer tx.Rollback()
	var total int
	if err = tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM items").Scan(&total); err != nil {
		return Item{}, err
	}
	if total >= s.maxItems {
		return Item{}, ErrLimitReached
	}
	created := s.now().Unix()
	res, err := tx.ExecContext(ctx, "INSERT INTO items(kind, body, due_at, created_at) VALUES (?, ?, ?, ?)", kind, body, dueAt, created)
	if err != nil {
		return Item{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Item{}, err
	}
	if err = tx.Commit(); err != nil {
		return Item{}, err
	}
	return Item{ID: id, Kind: kind, Body: body, DueAt: dueAt, CreatedAt: created}, nil
}

func (s *Store) List(ctx context.Context, kind string, limit int) ([]Item, error) {
	if !ValidKind(kind) {
		return nil, ErrInvalidKind
	}
	if limit <= 0 || limit > MaxListLimit {
		limit = MaxListLimit
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == nil {
		return nil, sql.ErrConnDone
	}
	query := "SELECT id, kind, body, due_at, created_at FROM items WHERE kind = ? ORDER BY id DESC LIMIT ?"
	if kind == KindReminder {
		query = "SELECT id, kind, body, due_at, created_at FROM items WHERE kind = ? ORDER BY CASE WHEN due_at = 0 THEN 1 ELSE 0 END, due_at ASC, id DESC LIMIT ?"
	}
	rows, err := s.db.QueryContext(ctx, query, kind, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []Item
	for rows.Next() {
		var it Item
		if err = rows.Scan(&it.ID, &it.Kind, &it.Body, &it.DueAt, &it.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, it)
	}
	return items, rows.Err()
}

func (s *Store) DeleteByQuery(ctx context.Context, kind, query string) (Item, error) {
	if !ValidKind(kind) {
		return Item{}, ErrInvalidKind
	}
	q := strings.ToLower(strings.Join(strings.Fields(query), " "))
	if q == "" {
		return Item{}, ErrInvalidBody
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == nil {
		return Item{}, sql.ErrConnDone
	}
	rows, err := s.db.QueryContext(ctx, "SELECT id, kind, body, due_at, created_at FROM items WHERE kind = ? ORDER BY id DESC LIMIT ?", kind, s.maxItems)
	if err != nil {
		return Item{}, err
	}
	var matched *Item
	for rows.Next() {
		var it Item
		if err = rows.Scan(&it.ID, &it.Kind, &it.Body, &it.DueAt, &it.CreatedAt); err != nil {
			rows.Close()
			return Item{}, err
		}
		if strings.Contains(strings.ToLower(it.Body), q) {
			c := it
			matched = &c
			break
		}
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return Item{}, err
	}
	if matched == nil {
		return Item{}, ErrNotFound
	}
	if _, err = s.db.ExecContext(ctx, "DELETE FROM items WHERE id = ?", matched.ID); err != nil {
		return Item{}, err
	}
	return *matched, nil
}

func (s *Store) Clear(ctx context.Context, kind string) (int64, error) {
	if !ValidKind(kind) {
		return 0, ErrInvalidKind
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == nil {
		return 0, sql.ErrConnDone
	}
	res, err := s.db.ExecContext(ctx, "DELETE FROM items WHERE kind = ?", kind)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (s *Store) Counts(ctx context.Context) (Counts, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == nil {
		return Counts{}, sql.ErrConnDone
	}
	rows, err := s.db.QueryContext(ctx, "SELECT kind, COUNT(*) FROM items GROUP BY kind")
	if err != nil {
		return Counts{}, err
	}
	defer rows.Close()
	var c Counts
	for rows.Next() {
		var kind string
		var n int
		if err = rows.Scan(&kind, &n); err != nil {
			return Counts{}, err
		}
		switch kind {
		case KindNote:
			c.Notes = n
		case KindShopping:
			c.Shopping = n
		case KindReminder:
			c.Reminders = n
		}
	}
	return c, rows.Err()
}
