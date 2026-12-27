package workspace

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/alexnakagama/inktrace/internal/memory"
)

// isolate keeps the user's database and git settings out of the test.
func isolate(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	t.Setenv("HOME", filepath.Join(root, "home"))
	t.Setenv("INKTRACE_DB", filepath.Join(root, "t.db"))
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CEILING_DIRECTORIES", root)
	return root
}

func open(t *testing.T, dir string) *Workspace {
	t.Helper()
	w, err := Open(context.Background(), dir)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { w.Close() })
	return w
}

func TestWorkspaceIsBoundToItsProject(t *testing.T) {
	isolate(t)
	ctx := context.Background()
	mine, other := open(t, t.TempDir()), open(t, t.TempDir())

	saved, err := mine.Remember(ctx, "gotcha", "token lives in vault", 0)
	if err != nil {
		t.Fatalf("remember: %v", err)
	}
	want := "#1 [gotcha] token lives in vault\n"
	if got, err := mine.Recall(ctx, "token"); err != nil || got != want {
		t.Errorf("recall: %q, %v, want %q", got, err, want)
	}
	if got, err := other.Recall(ctx, "token"); err != nil || got != "" {
		t.Errorf("recall from another project: %q, %v", got, err)
	}
	if err := other.Forget(ctx, saved.ID); !errors.Is(err, memory.ErrNotFound) {
		t.Errorf("forget from another project: %v", err)
	}
	if err := mine.Forget(ctx, saved.ID); err != nil {
		t.Errorf("forget: %v", err)
	}
}

func TestDigestDoesNotRecordTheProject(t *testing.T) {
	root := isolate(t)
	ctx := context.Background()
	if got, err := Digest(ctx, t.TempDir()); err != nil || got != "" {
		t.Fatalf("digest of an unknown folder: %q, %v", got, err)
	}

	db, err := sql.Open("sqlite", filepath.Join(root, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var projects int
	if err := db.QueryRow(`SELECT count(*) FROM projects`).Scan(&projects); err != nil || projects != 0 {
		t.Errorf("projects: %d, %v, want 0", projects, err)
	}
}

func TestDefaultDatabaseIsUnderHome(t *testing.T) {
	root := isolate(t)
	t.Setenv("INKTRACE_DB", "")
	open(t, t.TempDir())

	path := filepath.Join(root, "home", ".local", "share", "inktrace", "inktrace.db")
	if _, err := os.Stat(path); err != nil {
		t.Errorf("database: %v", err)
	}
}
