package notes

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestStorePermissionsLimitsAndParameterized(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "notes.db")
	st, err := Open(dbPath, 3)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	info, err := os.Stat(dbPath)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("perm=%o err=%v", info.Mode().Perm(), err)
	}

	ctx := context.Background()
	inj := "молоко'); DROP TABLE items; --"
	if _, err = st.Add(ctx, KindShopping, inj, 0); err != nil {
		t.Fatal(err)
	}
	if _, err = st.Add(ctx, KindNote, "проверить отчёт", 0); err != nil {
		t.Fatal(err)
	}
	if _, err = st.Add(ctx, KindReminder, "позвонить врачу", 1800000000); err != nil {
		t.Fatal(err)
	}
	if _, err = st.Add(ctx, KindNote, "лишняя запись", 0); !errors.Is(err, ErrLimitReached) {
		t.Fatalf("expected limit error, got %v", err)
	}

	counts, err := st.Counts(ctx)
	if err != nil || counts.Notes != 1 || counts.Shopping != 1 || counts.Reminders != 1 {
		t.Fatalf("counts=%+v err=%v", counts, err)
	}

	items, err := st.List(ctx, KindShopping, 10)
	if err != nil || len(items) != 1 || items[0].Body != inj {
		t.Fatalf("items=%+v err=%v", items, err)
	}

	del, err := st.DeleteByQuery(ctx, KindShopping, "молоко")
	if err != nil || del.Body != inj {
		t.Fatalf("delete=%+v err=%v", del, err)
	}
	if _, err = st.DeleteByQuery(ctx, KindShopping, "молоко"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected not found, got %v", err)
	}

	if _, err = st.Add(ctx, KindNote, strings.Repeat("а", MaxBodyRunes+1), 0); !errors.Is(err, ErrInvalidBody) {
		t.Fatalf("expected body limit error, got %v", err)
	}
}

func TestStoreRejectsSymlinkAndRelativePath(t *testing.T) {
	dir := t.TempDir()
	real := filepath.Join(dir, "real.db")
	if err := os.WriteFile(real, nil, 0600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link.db")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(link, 10); !errors.Is(err, ErrInvalidPath) {
		t.Fatalf("expected invalid path for symlink, got %v", err)
	}
	if _, err := Open("relative.db", 10); !errors.Is(err, ErrInvalidPath) {
		t.Fatalf("expected invalid path for relative, got %v", err)
	}
}

func TestStoreConcurrentRace(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "race.db"), 50)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := context.Background()
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 5; j++ {
				_, _ = st.Add(ctx, KindNote, "заметка", 0)
				_, _ = st.List(ctx, KindNote, 5)
				_, _ = st.Counts(ctx)
			}
		}()
	}
	wg.Wait()
	c, err := st.Counts(ctx)
	if err != nil || c.Notes != 40 {
		t.Fatalf("counts=%+v err=%v", c, err)
	}
}
