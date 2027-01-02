package store

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func testPath(t *testing.T) string {
	return filepath.Join(t.TempDir(), "Çalışma notları %20 #1", "veri", "notewise.db")
}

func openAt(t *testing.T, path string) *Store {
	t.Helper()
	s, err := Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func openTest(t *testing.T) *Store {
	t.Helper()
	return openAt(t, testPath(t))
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func wantErr(t *testing.T, err, want error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Fatalf("got error %v, want %v", err, want)
	}
}

// parallel calls f n times at once.
func parallel(n int, f func(i int)) {
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() { f(i) })
	}
	wg.Wait()
}

func TestOpenCreatesTheExactFile(t *testing.T) {
	path := testPath(t)
	s := openAt(t, path)
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
	_, err := s.db.Exec("INSERT INTO videos VALUES ('a', 'youtube', 'Şu İğne', '', 0)")
	must(t, err)
	must(t, s.Close())

	var title string
	err = openAt(t, path).db.QueryRow("SELECT title FROM videos").Scan(&title)
	if err != nil || title != "Şu İğne" {
		t.Errorf("after reopening: %q, %v", title, err)
	}
}

func TestDSNEscapesThePath(t *testing.T) {
	got, _, _ := strings.Cut(dsn(`/a b/ç?#%41.db`), "?")
	if want := "file:///a%20b/%C3%A7%3F%23%2541.db"; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestPragmasHoldForEveryConnection(t *testing.T) {
	s := openTest(t)
	for range 4 { // connections stay taken, so each round opens a new one
		conn, err := s.db.Conn(t.Context())
		must(t, err)
		defer conn.Close()
		for pragma, want := range map[string]string{"foreign_keys": "1", "journal_mode": "wal", "busy_timeout": "10000"} {
			var got string
			must(t, conn.QueryRowContext(t.Context(), "PRAGMA "+pragma).Scan(&got))
			if got != want {
				t.Errorf("%s is %s, want %s", pragma, got, want)
			}
		}
	}
}

func TestOpenRejectsNewerDatabase(t *testing.T) {
	path := testPath(t)
	s := openAt(t, path)
	_, err := s.db.Exec("PRAGMA user_version = 99")
	must(t, err)
	must(t, s.Close())
	if s, err := Open(t.Context(), path); err == nil {
		s.Close()
		t.Fatal("opened a database of a newer version")
	} else if !strings.Contains(err.Error(), "version 99") {
		t.Errorf("unclear error: %v", err)
	}
}

func TestOpenNewFileConcurrently(t *testing.T) {
	for range 5 {
		path := testPath(t)
		parallel(8, func(int) {
			s, err := Open(context.Background(), path)
			if err != nil {
				t.Error(err)
				return
			}
			t.Cleanup(func() { s.Close() })
			if _, err := s.db.Exec("SELECT id FROM notes"); err != nil {
				t.Error(err)
			}
		})
	}
}

func TestMigrationKeepsNotes(t *testing.T) {
	path := testPath(t)
	s := openAt(t, path)
	must(t, s.UpsertVideo(t.Context(), Video{ID: "a", Source: YouTube}))
	id, err := s.CreateNote(t.Context(), testNote("a"))
	must(t, err)
	// Back to the tables from before notes could be pinned.
	_, err = s.db.Exec("ALTER TABLE notes DROP COLUMN pinned; PRAGMA user_version = 2")
	must(t, err)
	must(t, s.Close())
	n, err := openAt(t, path).Note(t.Context(), id)
	if err != nil || n.Markdown != testNote("a").Markdown || n.Pinned {
		t.Errorf("after the migration: %+v, %v", n, err)
	}
}
