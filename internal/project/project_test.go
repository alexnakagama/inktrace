package project_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/alexnakagama/inktrace/internal/project"
	"github.com/alexnakagama/inktrace/internal/store"
)

// isolate keeps the user's git settings and repositories out of the test.
func isolate(t *testing.T) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CEILING_DIRECTORIES", root)
	return root
}

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	args = append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.invalid"}, args...)
	if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func mkdir(t *testing.T, path string) string {
	t.Helper()
	if err := os.MkdirAll(path, 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

func repo(t *testing.T, path, origin string) string {
	t.Helper()
	git(t, mkdir(t, path), "init", "-q")
	git(t, path, "commit", "-q", "--allow-empty", "-m", "x")
	if origin != "" {
		git(t, path, "remote", "add", "origin", origin)
	}
	return path
}

func detect(t *testing.T, dir string) []project.Alias {
	t.Helper()
	aliases, err := project.Detect(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	return aliases
}

func openDB(t *testing.T) *store.DB {
	t.Helper()
	db, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func resolve(t *testing.T, db *store.DB, dir string) int64 {
	t.Helper()
	id, err := db.ResolveProject(context.Background(), detect(t, dir))
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestOutsideGit(t *testing.T) {
	root := isolate(t)
	dir := mkdir(t, filepath.Join(root, "plain"))
	link := filepath.Join(root, "link")
	if err := os.Symlink(dir, link); err != nil {
		t.Fatal(err)
	}
	want := []project.Alias{{Kind: project.KindPath, Value: dir}}
	for _, d := range []string{dir, link} {
		if got := detect(t, d); !slices.Equal(got, want) {
			t.Errorf("Detect(%s) = %v", d, got)
		}
	}
}

func TestBrokenRepositoryFails(t *testing.T) {
	dir := isolate(t)
	if err := os.WriteFile(filepath.Join(dir, ".git"), []byte("gitdir: /nowhere\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := project.Detect(context.Background(), dir); err == nil {
		t.Fatalf("got %v, want an error", got)
	}
}

func TestOriginHasNoCredentials(t *testing.T) {
	root := isolate(t)
	for i, tt := range []struct{ origin, want string }{
		{"https://me:s3cret@Example.com/o/r.git", "https://example.com/o/r"},
		{"https://s3cret@example.com/o/r/?token=s3cret", "https://example.com/o/r"},
		{"ssh://git:s3cret@example.com/o/r.git", "ssh://git@example.com/o/r"},
		{"git@example.com:o/r.git", "git@example.com:o/r"},
		{"../up.git", filepath.Join(root, "up.git")},
	} {
		dir := repo(t, filepath.Join(root, string(rune('a'+i))), tt.origin)
		got := detect(t, dir)
		if last := got[len(got)-1]; last != (project.Alias{Kind: project.KindOrigin, Value: tt.want}) {
			t.Errorf("%s: got %v", tt.origin, last)
		}
	}
	for i, origin := range []string{"https://me:s3cret/x@example.com/r", "hg::https://me:s3cret@example.com/r"} {
		dir := repo(t, filepath.Join(root, "bad", string(rune('a'+i))), origin)
		_, err := project.Detect(context.Background(), dir)
		if err == nil || strings.Contains(err.Error(), "s3cret") {
			t.Errorf("%s: err = %v", origin, err)
		}
	}
}

func TestSameProject(t *testing.T) {
	root := isolate(t)
	db := openDB(t)
	main := repo(t, filepath.Join(root, "main"), "")
	id := resolve(t, db, main)

	tree := filepath.Join(root, "tree")
	git(t, main, "worktree", "add", "-q", tree)
	if got := resolve(t, db, tree); got != id {
		t.Errorf("worktree: %d, want %d", got, id)
	}
	if got := resolve(t, db, mkdir(t, filepath.Join(main, "sub"))); got != id {
		t.Errorf("subdirectory: %d, want %d", got, id)
	}
	if got := resolve(t, db, filepath.Join(main, ".git")); got != id {
		t.Errorf("git directory: %d, want %d", got, id)
	}
	// A remote added later does not orphan memories, and clones share them.
	git(t, main, "remote", "add", "origin", "https://example.com/o/r.git")
	if got := resolve(t, db, main); got != id {
		t.Errorf("with origin: %d, want %d", got, id)
	}
	if got := resolve(t, db, repo(t, filepath.Join(root, "clone"), "https://example.com/o/r")); got != id {
		t.Errorf("clone: %d, want %d", got, id)
	}
	if got := resolve(t, db, repo(t, filepath.Join(root, "fork"), "https://example.com/me/r")); got == id {
		t.Error("fork shares the project")
	}

	plain := mkdir(t, filepath.Join(root, "plain"))
	before := resolve(t, db, plain)
	repo(t, plain, "")
	if got := resolve(t, db, plain); got != before || got == id {
		t.Errorf("after git init: %d, want %d", got, before)
	}
}

func TestConflictingAliasesFail(t *testing.T) {
	root := isolate(t)
	db := openDB(t)
	a := repo(t, filepath.Join(root, "a"), "https://example.com/o/a")
	b := repo(t, filepath.Join(root, "b"), "https://example.com/o/b")
	resolve(t, db, a)
	resolve(t, db, b)

	// First another project's origin, then an origin nobody has.
	for _, origin := range []string{"https://example.com/o/b", "https://example.com/o/new"} {
		git(t, a, "remote", "set-url", "origin", origin)
		if id, err := db.ResolveProject(context.Background(), detect(t, a)); err == nil {
			t.Errorf("%s: resolved to %d, want an error", origin, id)
		}
	}
	if _, err := db.ResolveProject(context.Background(), nil); err == nil {
		t.Error("no aliases: want an error")
	}
}

func TestMovedPath(t *testing.T) {
	root := isolate(t)
	real := mkdir(t, filepath.Join(root, "real"))
	link := filepath.Join(root, "link")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}

	t.Chdir(real)
	for name, tc := range map[string]struct{ path, want string }{
		"gone":           {filepath.Join(real, "old"), filepath.Join(real, "old")},
		"linked parent":  {filepath.Join(link, "old"), filepath.Join(real, "old")},
		"missing parent": {filepath.Join(link, "a", "b"), filepath.Join(real, "a", "b")},
		"relative":       {"old/", filepath.Join(real, "old")},
	} {
		if got, err := project.MovedPath(tc.path); got != tc.want || err != nil {
			t.Errorf("%s: %q, %v, want %q", name, got, err, tc.want)
		}
	}

	dangling := filepath.Join(root, "dangling")
	if err := os.Symlink(filepath.Join(root, "nowhere"), dangling); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{real, link, dangling, "."} {
		if got, err := project.MovedPath(path); err == nil {
			t.Errorf("%s: %q, want error", path, got)
		}
	}
}

func TestRecordedPath(t *testing.T) {
	root := isolate(t)
	real := mkdir(t, filepath.Join(root, "real"))
	link := filepath.Join(root, "link")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}

	t.Chdir(real)
	for name, tc := range map[string]struct{ path, want string }{
		"existing": {real, real},
		"symlink":  {link, real},
		"relative": {".", real},
		"gone":     {filepath.Join(link, "a", "b"), filepath.Join(real, "a", "b")},
	} {
		if got, err := project.RecordedPath(tc.path); got != tc.want || err != nil {
			t.Errorf("%s: %q, %v, want %q", name, got, err, tc.want)
		}
	}
}

func TestHead(t *testing.T) {
	ctx := context.Background()
	root := isolate(t)
	if got := project.Head(ctx, root); got != "" {
		t.Errorf("outside git = %q", got)
	}
	empty := mkdir(t, filepath.Join(root, "empty"))
	git(t, empty, "init", "-q")
	if got := project.Head(ctx, empty); got != "" {
		t.Errorf("without commits = %q", got)
	}
	dir := repo(t, filepath.Join(root, "repo"), "")
	out, err := exec.Command("git", "-C", dir, "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	if got, want := project.Head(ctx, mkdir(t, filepath.Join(dir, "sub"))), strings.TrimSpace(string(out)); got != want {
		t.Errorf("Head = %q, want %q", got, want)
	}
}
