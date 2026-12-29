package notes

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ncruces/go-sqlite3"
)

func TestCycleDNotesPageLimit(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "notes.db"), 500)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := t.Context()
	s.now = func() time.Time { return time.Unix(700000, 0) }
	if _, err := s.db.ExecContext(ctx, "PRAGMA max_page_count=1"); err != nil {
		t.Fatal(err)
	}
	var accepted int
	for ; accepted < 128; accepted++ {
		if _, err := s.Add(ctx, KindNote, strings.Repeat("q", 280), 0); err != nil {
			if !errors.Is(err, sqlite3.FULL) {
				t.Fatalf("expected SQLITE_FULL, got %v", err)
			}
			break
		}
	}
	if accepted == 0 || accepted == 128 {
		t.Fatal("page cap did not exercise a partial workload")
	}
	start := time.Now()
	if _, err := s.db.ExecContext(ctx, "PRAGMA max_page_count=10000"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Add(ctx, KindNote, "синтетическая запись", 0); err != nil {
		t.Fatal(err)
	}
	counts, err := s.Counts(ctx)
	if err != nil || counts.Notes != accepted+1 {
		t.Fatalf("after capacity recovery notes=%d accepted=%d err=%v", counts.Notes, accepted, err)
	}
	t.Logf("sqlite_full_after=%d recovery_us=%d recovered_count=%d", accepted, time.Since(start).Microseconds(), counts.Notes)
}
