package store_test

import (
	"database/sql"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aurimasniekis/go-x/keyring"

	"github.com/aurimasniekis/go-aircheck/internal/store"
)

func TestBackupBesideRunningStore(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "aircheck.db")
	kw, err := keyring.NewLocalWrapper(keyring.GenerateKEK())
	if err != nil {
		t.Fatal(err)
	}
	// Open takes the single-writer lock, as serve does.
	st, err := store.Open(t.Context(), dbPath, kw, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if _, err := st.Write().ExecContext(t.Context(), "CREATE TABLE backup_probe (n INTEGER)"); err != nil {
		t.Fatal(err)
	}

	// The server keeps writing while the backups are taken.
	stop := make(chan struct{})
	var wg sync.WaitGroup
	var writerErr error
	var inserts atomic.Int64
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			select {
			case <-stop:
				return
			default:
				if _, err := st.Write().ExecContext(t.Context(), "INSERT INTO backup_probe VALUES (1)"); err != nil {
					writerErr = err
					return
				}
				inserts.Add(1)
			}
		}
	}()
	defer func() {
		close(stop)
		wg.Wait()
		if writerErr != nil {
			t.Errorf("the writer failed while backups ran: %v", writerErr)
		}
		if inserts.Load() == 0 {
			t.Error("no insert happened while the backups ran")
		}
	}()

	dir := filepath.Join(t.TempDir(), "backups")
	start := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	var last string
	for i := range 5 {
		last, err = store.Backup(t.Context(), dbPath, dir, 3, start.Add(time.Duration(i)*time.Second))
		if err != nil {
			t.Fatalf("backup %d: %v", i, err)
		}
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 3 {
		t.Fatalf("kept %d files, want 3: %v", len(entries), entries)
	}
	if want := "aircheck-20260102T030409Z.db"; entries[2].Name() != want || filepath.Base(last) != want {
		t.Errorf("newest = %s (returned %s), want %s", entries[2].Name(), last, want)
	}
	if entries[0].Name() != "aircheck-20260102T030407Z.db" {
		t.Errorf("oldest kept = %s", entries[0].Name())
	}

	cp, err := sql.Open("sqlite", "file:"+last+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer cp.Close()
	var res string
	if err := cp.QueryRow("PRAGMA integrity_check").Scan(&res); err != nil || res != "ok" {
		t.Fatalf("integrity_check = %q, %v", res, err)
	}
	var rows int
	if err := cp.QueryRow("SELECT count(*) FROM backup_probe").Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows == 0 {
		t.Error("the copy holds none of the rows written before it")
	}
}

func TestBackupPartialFiles(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "aircheck.db")
	kw, _ := keyring.NewLocalWrapper(keyring.GenerateKEK())
	st, err := store.Open(t.Context(), dbPath, kw, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	dir := t.TempDir()
	stale := filepath.Join(dir, "aircheck-old.partial")
	fresh := filepath.Join(dir, "aircheck-new.partial")
	for _, p := range []string{stale, fresh} {
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now()
	if err := os.Chtimes(stale, now.Add(-3*time.Hour), now.Add(-3*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Backup(t.Context(), dbPath, dir, 3, now); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(stale); err == nil {
		t.Error("a stale partial file was kept")
	}
	if _, err := os.Stat(fresh); err != nil {
		t.Error("a recent partial file was removed")
	}
	left, _ := filepath.Glob(filepath.Join(dir, "*.partial"))
	if len(left) != 1 {
		t.Errorf("partial files left behind: %v", left)
	}
}

func TestBackupPruneLeavesOtherFiles(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "aircheck.db")
	kw, _ := keyring.NewLocalWrapper(keyring.GenerateKEK())
	st, err := store.Open(t.Context(), dbPath, kw, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	dir := t.TempDir()
	other := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(other, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	for i := range 3 {
		if _, err := store.Backup(t.Context(), dbPath, dir, 1, now.Add(time.Duration(i)*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(other); err != nil {
		t.Error("pruning removed an unrelated file")
	}
	if m, _ := filepath.Glob(filepath.Join(dir, "aircheck-*.db")); len(m) != 1 {
		t.Errorf("kept %v, want one", m)
	}
	if _, err := store.Backup(t.Context(), dbPath, dir, 0, now); err == nil {
		t.Error("keep 0 accepted")
	}
}

// A relative data directory or backup directory must work: the copy is
// written, and it opens. Names with spaces, % and # are the ones a naive file
// URL gets wrong. A "?" in the data directory is refused by the store before
// any backup runs, so only the backup directory takes one.
func TestBackupRelativePaths(t *testing.T) {
	cases := []struct{ db, dir string }{
		{"data", "backups"},
		{"my data", "my backups"},
		{"100%", "100%25 backups"},
		{"a#b", "a#b"},
		{"data", "what?"},
	}
	for _, c := range cases {
		for _, relDB := range []bool{true, false} {
			for _, relDir := range []bool{true, false} {
				t.Run(fmt.Sprintf("db=%q dir=%q relDB=%t relDir=%t", c.db, c.dir, relDB, relDir), func(t *testing.T) {
					root := t.TempDir()
					t.Chdir(root)
					kw, err := keyring.NewLocalWrapper(keyring.GenerateKEK())
					if err != nil {
						t.Fatal(err)
					}
					dbPath := filepath.Join(root, c.db, "aircheck.db")
					if relDB {
						dbPath = filepath.Join(c.db, "aircheck.db")
					}
					if err := os.MkdirAll(filepath.Dir(dbPath), 0o700); err != nil {
						t.Fatal(err)
					}
					st, err := store.Open(t.Context(), dbPath, kw, slog.New(slog.DiscardHandler))
					if err != nil {
						t.Fatal(err)
					}
					t.Cleanup(func() { _ = st.Close() })

					dir := filepath.Join(root, c.dir)
					if relDir {
						dir = c.dir
					}
					now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
					last, err := store.Backup(t.Context(), dbPath, dir, 3, now)
					if err != nil {
						t.Fatalf("backup: %v", err)
					}
					if want := "aircheck-20260102T030405Z.db"; filepath.Base(last) != want {
						t.Errorf("file = %s, want %s", last, want)
					}
					abs, err := filepath.Abs(last)
					if err != nil {
						t.Fatal(err)
					}
					if _, err := os.Stat(abs); err != nil {
						t.Fatalf("no file written: %v", err)
					}
					u := url.URL{Scheme: "file", Path: abs, RawQuery: "mode=ro"}
					cp, err := sql.Open("sqlite", u.String())
					if err != nil {
						t.Fatal(err)
					}
					defer cp.Close()
					var res string
					if err := cp.QueryRow("PRAGMA integrity_check").Scan(&res); err != nil || res != "ok" {
						t.Fatalf("integrity_check = %q, %v", res, err)
					}
				})
			}
		}
	}
}
