package workspace

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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

	saved, err := mine.Remember(ctx, "gotcha", "token lives in vault", false, 0)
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

func TestGlobalMemoriesReachEveryProject(t *testing.T) {
	root := isolate(t)
	ctx := context.Background()
	one, two := t.TempDir(), t.TempDir()

	saved, err := open(t, one).Remember(ctx, "preference", "small diffs", true, 0)
	if err != nil {
		t.Fatalf("remember: %v", err)
	}
	want := "#1 [preference, global] small diffs\n"
	if got, err := Digest(ctx, two); err != nil || !strings.HasSuffix(got, "\n"+want) {
		t.Errorf("digest: %q, %v, want it to end with %q", got, err, want)
	}
	db, err := sql.Open("sqlite", filepath.Join(root, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var projects int
	// Only the folder that saved it is recorded.
	if err := db.QueryRow(`SELECT count(*) FROM projects`).Scan(&projects); err != nil || projects != 1 {
		t.Errorf("projects: %d, %v, want 1", projects, err)
	}
	other := open(t, two)
	if got, err := other.Recall(ctx, "diffs"); err != nil || got != want {
		t.Errorf("recall: %q, %v, want %q", got, err, want)
	}
	if err := other.Forget(ctx, saved.ID); err != nil {
		t.Errorf("forget: %v", err)
	}
	if got, err := Digest(ctx, one); err != nil || got != "" {
		t.Errorf("digest after forget: %q, %v", got, err)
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

func TestLinkProject(t *testing.T) {
	root := isolate(t)
	ctx := context.Background()
	before, after := filepath.Join(root, "before"), filepath.Join(root, "after")
	if out, err := exec.Command("git", "init", "-q", before).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}
	if _, err := open(t, before).Remember(ctx, "gotcha", "token lives in vault", false, 0); err != nil {
		t.Fatalf("remember: %v", err)
	}
	if err := os.Rename(before, after); err != nil {
		t.Fatal(err)
	}

	if n, err := LinkProject(ctx, after, before, false); n != 0 || err != nil {
		t.Fatalf("link: %d, %v", n, err)
	}
	want := "#1 [gotcha] token lives in vault\n"
	if got, err := open(t, after).Recall(ctx, "token"); err != nil || got != want {
		t.Errorf("recall: %q, %v, want %q", got, err, want)
	}
	if got, err := Digest(ctx, after); err != nil || !strings.HasSuffix(got, "\n"+want) {
		t.Errorf("digest: %q, %v, want it to end with %q", got, err, want)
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
