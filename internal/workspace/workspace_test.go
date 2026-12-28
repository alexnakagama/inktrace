package workspace

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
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

	saved, err := mine.Remember(ctx, "gotcha", "token lives in vault", false, 0, nil)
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

	saved, err := open(t, one).Remember(ctx, "preference", "small diffs", true, 0, nil)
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
	if got, err := Digest(ctx, one); err != nil || strings.Contains(got, "#") {
		t.Errorf("digest after forget: %q, %v", got, err)
	}
}

func TestDigestDoesNotRecordTheProject(t *testing.T) {
	root := isolate(t)
	ctx := context.Background()
	if got, err := Digest(ctx, t.TempDir()); err != nil || strings.Contains(got, "#") {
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

func TestList(t *testing.T) {
	root := isolate(t)
	ctx := context.Background()
	one, two := t.TempDir(), t.TempDir()

	for _, m := range []struct {
		dir, text string
		global    bool
	}{
		{one, "token lives in vault", false},
		{two, "tests need docker", false},
		{one, "small diffs", true},
	} {
		if _, err := open(t, m.dir).Remember(ctx, "fact", m.text, m.global, 0, nil); err != nil {
			t.Fatalf("remember %q: %v", m.text, err)
		}
	}
	global := "#3 [fact, global] small diffs\n"
	for _, tc := range []struct{ name, dir, want string }{
		{"one", one, global + "#1 [fact] token lives in vault\n"},
		{"two", two, global + "#2 [fact] tests need docker\n"},
		{"unknown", t.TempDir(), global},
	} {
		if got, err := List(ctx, tc.dir, "", false); err != nil || got != tc.want {
			t.Errorf("list %s: %q, %v, want %q", tc.name, got, err, tc.want)
		}
		// None of them names a file, so none can be stale.
		if got, err := List(ctx, tc.dir, "", true); err != nil || got != "" {
			t.Errorf("list stale %s: %q, %v", tc.name, got, err)
		}
	}

	db, err := sql.Open("sqlite", filepath.Join(root, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var projects int
	// Listing the unknown folder did not record it.
	if err := db.QueryRow(`SELECT count(*) FROM projects`).Scan(&projects); err != nil || projects != 2 {
		t.Errorf("projects: %d, %v, want 2", projects, err)
	}
}

func TestLinkProject(t *testing.T) {
	root := isolate(t)
	ctx := context.Background()
	before, after := filepath.Join(root, "before"), filepath.Join(root, "after")
	if out, err := exec.Command("git", "init", "-q", before).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}
	if _, err := open(t, before).Remember(ctx, "gotcha", "token lives in vault", false, 0, nil); err != nil {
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

func TestForgetProject(t *testing.T) {
	root := isolate(t)
	ctx := context.Background()
	real := filepath.Join(root, "real")
	link := filepath.Join(root, "link")
	if err := os.Mkdir(real, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())

	for _, tt := range []struct {
		name    string
		removed bool
		// given is the name of the project, from its folder's path.
		given func(dir string) string
	}{
		{"present", false, func(dir string) string { return dir }},
		{"deleted", true, func(dir string) string { return dir }},
		{"symlink", false, func(dir string) string { return filepath.Join(link, filepath.Base(dir)) }},
		{"deleted behind a symlink", true, func(dir string) string { return filepath.Join(link, filepath.Base(dir)) }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := filepath.Join(real, strings.ReplaceAll(tt.name, " ", "-"))
			if err := os.Mkdir(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			if _, err := open(t, dir).Remember(ctx, "gotcha", "token lives in vault", false, 0, nil); err != nil {
				t.Fatalf("remember: %v", err)
			}
			if tt.removed {
				if err := os.Remove(dir); err != nil {
					t.Fatal(err)
				}
			}
			for _, dryRun := range []bool{true, false} {
				got, err := ForgetProject(ctx, tt.given(dir), dryRun)
				if err != nil || got.Memories != 1 {
					t.Fatalf("dry run %v: %+v, %v", dryRun, got, err)
				}
			}
			if got, err := ForgetProject(ctx, tt.given(dir), true); err == nil {
				t.Errorf("forgotten project still there: %+v", got)
			}
		})
	}

	// An empty name is not the current folder.
	here := t.TempDir()
	t.Chdir(here)
	if _, err := open(t, here).Remember(ctx, "gotcha", "token lives in vault", false, 0, nil); err != nil {
		t.Fatalf("remember: %v", err)
	}
	if got, err := ForgetProject(ctx, "", false); err == nil {
		t.Errorf("empty name: %+v", got)
	}
}

func TestStaleMark(t *testing.T) {
	for _, tt := range []struct {
		name string
		git  bool
		// sub is the folder the memory is saved from, and path the file seen
		// from there.
		sub, path string
	}{
		{"root of a repository", true, "", "sub/a.go"},
		{"subfolder of a repository", true, "sub", "a.go"},
		{"outside git", false, "", "sub/a.go"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			root := filepath.Join(isolate(t), "p")
			ctx := context.Background()
			file := filepath.Join(root, "sub", "a.go")
			if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
				t.Fatal(err)
			}
			write := func(content string) {
				t.Helper()
				if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			write("old")
			if tt.git {
				if out, err := exec.Command("git", "init", "-q", root).CombinedOutput(); err != nil {
					t.Fatalf("git init: %v: %s", err, out)
				}
			}
			dir := filepath.Join(root, tt.sub)
			w := open(t, dir)
			save := func() memory.Saved {
				t.Helper()
				saved, err := w.Remember(ctx, "decision", "port is 80", false, 0, []string{tt.path})
				if err != nil {
					t.Fatalf("remember: %v", err)
				}
				return saved
			}
			check := func(label string) {
				t.Helper()
				want := "#1 [" + label + "] port is 80\n"
				if got, err := w.Recall(ctx, "port"); err != nil || got != want {
					t.Errorf("recall: %q, %v, want %q", got, err, want)
				}
				if got, err := Digest(ctx, dir); err != nil || !strings.HasSuffix(got, "\n"+want) {
					t.Errorf("digest: %q, %v, want it to end with %q", got, err, want)
				}
			}

			save()
			check("decision")
			write("new")
			check("decision, may be stale")
			if saved := save(); !saved.FilesUpdated {
				t.Errorf("saved again: %+v", saved)
			}
			check("decision")

			write("newer")
			check("decision, may be stale")
			if err := w.Confirm(ctx, 1); err != nil {
				t.Fatalf("confirm: %v", err)
			}
			check("decision")
		})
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

func TestProvenance(t *testing.T) {
	root := isolate(t)
	ctx := context.Background()
	repo, plain := filepath.Join(root, "repo"), t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		args = append([]string{"-C", repo, "-c", "user.name=t", "-c", "user.email=t@example.invalid"}, args...)
		out, err := exec.Command("git", args...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	if err := os.Mkdir(repo, 0o700); err != nil {
		t.Fatal(err)
	}
	git("init", "-q")
	git("commit", "-q", "--allow-empty", "-m", "x")
	head := git("rev-parse", "HEAD")

	for _, tt := range []struct {
		dir, text string
		global    bool
		want      string
	}{
		{repo, "in a repo", false, "    saved by: codex, session S, at commit " + head[:12] + "\n"},
		{plain, "outside git", false, "    saved by: codex, session S\n"},
		{repo, "everywhere", true, "    saved by: codex, session S\n"},
	} {
		w := open(t, tt.dir)
		w.SetSource("codex", "S")
		saved, err := w.Remember(ctx, "", tt.text, tt.global, 0, nil)
		if err != nil {
			t.Fatalf("%s: %v", tt.text, err)
		}
		label := "fact"
		if tt.global {
			label += ", global"
		}
		want := fmt.Sprintf("#%d [%s] %s\n%s", saved.ID, label, tt.text, tt.want)
		if got, err := w.RecallID(ctx, saved.ID); err != nil || got != want {
			t.Errorf("%s: %q, %v, want %q", tt.text, got, err, want)
		}
	}
}

func TestUsageLog(t *testing.T) {
	isolate(t)
	ctx := context.Background()
	dir := t.TempDir()
	w := open(t, dir)
	if _, err := w.Remember(ctx, "", "token lives in vault", false, 0, nil); err != nil {
		t.Fatalf("remember: %v", err)
	}
	if _, err := w.Recall(ctx, "token"); err != nil {
		t.Fatalf("recall: %v", err)
	}
	if got, err := Usage(ctx); err != nil || got != "" {
		t.Fatalf("usage after a plain recall: %q, %v", got, err)
	}

	if _, err := Digest(ctx, dir); err != nil {
		t.Fatalf("digest: %v", err)
	}
	w.LogUsage()
	if _, err := w.Recall(ctx, "token"); err != nil {
		t.Fatalf("recall: %v", err)
	}
	got, err := Usage(ctx)
	if err != nil || !strings.Contains(got, "\ndigest: 1 times,") || !strings.Contains(got, "\nrecall: 1 times,") {
		t.Errorf("usage: %q, %v", got, err)
	}
}

func TestExportAndImportFiles(t *testing.T) {
	root := isolate(t)
	ctx := context.Background()
	path := filepath.Join(root, "export.json")

	if n, err := Export(ctx, path); err != nil || n != 0 {
		t.Fatalf("export of nothing: %d, %v", n, err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("export of nothing made a file: %v", err)
	}

	w := open(t, t.TempDir())
	if _, err := w.Remember(ctx, "gotcha", "token lives in vault", false, 0, nil); err != nil {
		t.Fatalf("remember: %v", err)
	}
	if n, err := Export(ctx, path); err != nil || n != 1 {
		t.Fatalf("export: %d, %v", n, err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Errorf("mode %o, want 600", mode)
	}
	if _, err := Export(ctx, path); !errors.Is(err, os.ErrExist) {
		t.Errorf("export over a file: %v", err)
	}

	if r, err := Import(ctx, path, false); err != nil || r.Added != 0 || r.Known != 1 {
		t.Errorf("import: %+v, %v", r, err)
	}

	bad := filepath.Join(root, "bad.json")
	if err := os.WriteFile(bad, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(root, "other.db")
	t.Setenv("INKTRACE_DB", other)
	if _, err := Import(ctx, bad, false); err == nil {
		t.Error("imported a bad file")
	}
	if _, err := os.Stat(other); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a bad file opened the database: %v", err)
	}
}

func TestCheck(t *testing.T) {
	root := isolate(t)
	ctx := context.Background()
	database := filepath.Join(root, "t.db")
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	if got, want := Check(ctx, dir), (Status{Database: database, Project: dir}); got != want {
		t.Errorf("unknown folder: %+v, want %+v", got, want)
	}
	db, err := sql.Open("sqlite", database)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var projects int
	if err := db.QueryRow(`SELECT count(*) FROM projects`).Scan(&projects); err != nil || projects != 0 {
		t.Errorf("projects: %d, %v, want 0", projects, err)
	}

	if _, err := open(t, dir).Remember(ctx, "fact", "small diffs", false, 0, nil); err != nil {
		t.Fatalf("remember: %v", err)
	}
	if got, want := Check(ctx, dir), (Status{Database: database, Project: dir, Known: true}); got != want {
		t.Errorf("known folder: %+v, want %+v", got, want)
	}
}

func TestCheckConflictingAliases(t *testing.T) {
	root := isolate(t)
	ctx := context.Background()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(root, "other")
	git := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	// The folder is one project by its path, and another by its new origin.
	open(t, dir)
	git("init", "-q", other)
	git("-C", other, "remote", "add", "origin", "https://example.com/a/b")
	open(t, other)
	git("init", "-q", dir)
	git("-C", dir, "remote", "add", "origin", "https://example.com/a/b")

	got := Check(ctx, dir)
	if got.ProjectErr == nil || got.DatabaseErr != nil || got.Known || got.Project != dir {
		t.Errorf("Check = %+v, want a project error", got)
	}
}

func TestCheckBadDatabase(t *testing.T) {
	root := isolate(t)
	t.Setenv("INKTRACE_DB", root)
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	got := Check(context.Background(), dir)
	if got.DatabaseErr == nil || got.ProjectErr != nil || got.Known || got.Project != dir || got.Database != root {
		t.Errorf("Check = %+v, want a database error", got)
	}
}
