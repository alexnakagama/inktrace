package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/alexnakagama/inktrace/internal/memory"
	"github.com/alexnakagama/inktrace/internal/version"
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
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("CODEX_HOME", "")
	return root
}

func runIn(t *testing.T, dir string, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	t.Chdir(dir)
	var out, errOut strings.Builder
	code = Run(context.Background(), args, &out, &errOut)
	return code, out.String(), errOut.String()
}

func TestProjectsStaySeparate(t *testing.T) {
	isolate(t)
	one, two := t.TempDir(), t.TempDir()

	if code, out, errOut := runIn(t, one, "remember", "--kind", "gotcha", "token lives in vault"); code != 0 || out != "saved #1\n" {
		t.Fatalf("remember: %d %q %q", code, out, errOut)
	}
	if code, _, errOut := runIn(t, two, "remember", "token of the second project"); code != 0 {
		t.Fatalf("remember: %d %q", code, errOut)
	}
	for dir, want := range map[string]string{
		one: "#1 [gotcha] token lives in vault\n",
		two: "#2 [fact] token of the second project\n",
	} {
		if code, out, errOut := runIn(t, dir, "recall", "token"); code != 0 || out != want {
			t.Errorf("recall: %d %q %q, want %q", code, out, errOut, want)
		}
	}
	if code, out, errOut := runIn(t, t.TempDir(), "recall", "token"); code != 0 || out != "" || errOut == "" {
		t.Errorf("third project: %d %q %q", code, out, errOut)
	}
}

func TestAllProjects(t *testing.T) {
	root := isolate(t)
	one, two, broken := filepath.Join(root, "one"), filepath.Join(root, "two"), filepath.Join(root, "broken")
	for _, dir := range []string{one, two, broken} {
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	// Project detection fails here, and the search must not need it.
	if err := os.WriteFile(filepath.Join(broken, ".git"), []byte("gitdir: missing\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct {
		dir  string
		args []string
	}{
		{one, []string{"remember", "token lives in vault"}},
		{two, []string{"remember", "token of the second project"}},
	} {
		if code, _, errOut := runIn(t, step.dir, step.args...); code != exitOK {
			t.Fatalf("%q: %d %q", step.args, code, errOut)
		}
	}

	// Temporary paths can exceed the cap on a project's name (they do on
	// macOS), which keeps only its end.
	first := regexp.MustCompile(`(?m)^#1 \[fact, [^\]]*/one\] token lives in vault\n`)
	second := regexp.MustCompile(`(?m)^#2 \[fact, [^\]]*/two\] token of the second project\n`)
	code, out, errOut := runIn(t, broken, "recall", "--all-projects", "token")
	if code != exitOK || errOut != "" || strings.Count(out, "\n") != 2 ||
		!first.MatchString(out) || !second.MatchString(out) {
		t.Errorf("recall: %d %q %q", code, out, errOut)
	}
	if code, out, errOut := runIn(t, broken, "recall", "--all-projects", "--id", "2"); code != exitOK ||
		strings.Count(out, "\n") != 1 || !second.MatchString(out) {
		t.Errorf("recall --id: %d %q %q", code, out, errOut)
	}
	if code, out, errOut := runIn(t, broken, "recall", "--all-projects", "nothing"); code != exitOK || out != "" || errOut != "no memories found\n" {
		t.Errorf("no match: %d %q %q", code, out, errOut)
	}
}

func TestProjects(t *testing.T) {
	root := isolate(t)
	one, broken := filepath.Join(root, "one"), filepath.Join(root, "broken")
	for _, dir := range []string{one, broken} {
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	// Project detection fails here, and the list must not need it.
	if err := os.WriteFile(filepath.Join(broken, ".git"), []byte("gitdir: missing\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, out, errOut := runIn(t, broken, "projects"); code != exitOK || out != "" || errOut != "no memories found\n" {
		t.Errorf("empty: %d %q %q", code, out, errOut)
	}
	for _, args := range [][]string{
		{"remember", "token lives in vault"},
		{"remember", "--global", "small diffs"},
	} {
		if code, _, errOut := runIn(t, one, args...); code != exitOK {
			t.Fatalf("%q: %d %q", args, code, errOut)
		}
	}

	want := regexp.MustCompile(`^.*/one: 1 memory, last saved \d{4}-\d\d-\d\d\nglobal: 1 memory, last saved \d{4}-\d\d-\d\d\n$`)
	if code, out, errOut := runIn(t, broken, "projects"); code != exitOK || errOut != "" || !want.MatchString(out) {
		t.Errorf("projects: %d %q %q", code, out, errOut)
	}
}

func TestGlobal(t *testing.T) {
	isolate(t)
	one, two := t.TempDir(), t.TempDir()
	const entry = "#1 [preference, global] small diffs\n"

	if code, out, errOut := runIn(t, one, "remember", "--global", "--kind", "preference", "small diffs"); code != exitOK || out != "saved #1\n" {
		t.Fatalf("remember: %d %q %q", code, out, errOut)
	}
	if code, out, errOut := runIn(t, two, "recall", "diffs"); code != exitOK || out != entry {
		t.Errorf("recall: %d %q %q", code, out, errOut)
	}
	if code, out, errOut := runIn(t, two, "digest"); code != exitOK || !strings.HasSuffix(out, "\n"+entry) {
		t.Errorf("digest: %d %q %q", code, out, errOut)
	}
	if code, out, errOut := runIn(t, two, "forget", "1"); code != exitOK || out != "forgot #1\n" {
		t.Errorf("forget: %d %q %q", code, out, errOut)
	}
	if code, out, _ := runIn(t, one, "recall", "diffs"); code != exitOK || out != "" {
		t.Errorf("recall after forget: %d %q", code, out)
	}
}

func TestRecallID(t *testing.T) {
	isolate(t)
	mine, other := t.TempDir(), t.TempDir()
	for _, args := range [][]string{
		{"remember", "first note"},
		{"remember", "--global", "--kind", "preference", "small diffs"},
	} {
		if code, _, errOut := runIn(t, mine, args...); code != exitOK {
			t.Fatalf("%q: %d %q", args, code, errOut)
		}
	}

	for _, step := range []struct {
		dir, id, want string
	}{
		{mine, "1", "#1 [fact] first note\n"},
		{mine, "#1", "#1 [fact] first note\n"},
		{other, "2", "#2 [preference, global] small diffs\n"},
	} {
		if code, out, errOut := runIn(t, step.dir, "recall", "--id", step.id); code != exitOK || out != step.want {
			t.Errorf("recall --id %s: %d %q %q, want %q", step.id, code, out, errOut, step.want)
		}
	}
	for _, id := range []string{"1", "3"} {
		if code, out, errOut := runIn(t, other, "recall", "--id", id); code != exitError || out != "" || !strings.Contains(errOut, "not found") {
			t.Errorf("recall --id %s: %d %q %q", id, code, out, errOut)
		}
	}
}

func TestForget(t *testing.T) {
	isolate(t)
	mine, other := t.TempDir(), t.TempDir()
	for _, text := range []string{"first note", "second note"} {
		if code, _, errOut := runIn(t, mine, "remember", text); code != 0 {
			t.Fatalf("remember: %d %q", code, errOut)
		}
	}

	if code, out, errOut := runIn(t, other, "forget", "1"); code != exitError || out != "" || !strings.Contains(errOut, "not found") {
		t.Errorf("other project: %d %q %q", code, out, errOut)
	}
	for _, arg := range []string{"1", "#2"} {
		want := "forgot #" + strings.TrimPrefix(arg, "#") + "\n"
		if code, out, errOut := runIn(t, mine, "forget", arg); code != exitOK || out != want {
			t.Errorf("forget %s: %d %q %q", arg, code, out, errOut)
		}
	}
	if code, out, _ := runIn(t, mine, "recall", "note"); code != exitOK || out != "" {
		t.Errorf("recall after forget: %d %q", code, out)
	}
}

func TestSupersedes(t *testing.T) {
	isolate(t)
	dir := t.TempDir()
	const hint = "similar entries (to replace one, run the same command with --supersedes ID):\n"

	for _, step := range []struct {
		args []string
		out  string
	}{
		{[]string{"remember", "the server port is 80"}, "saved #1\n"},
		{[]string{"remember", "the server port is 80"}, "already saved as #1\n"},
		{[]string{"remember", "the server port is 8080"}, "saved #2\n" + hint + "#1 [fact] the server port is 80\n"},
		// Rerunning with the flag links the old entry to the one just saved.
		{[]string{"remember", "--supersedes", "1", "the server port is 8080"}, "already saved as #2, superseding #1\n"},
		{[]string{"remember", "--supersedes", "#2", "tests need docker"}, "saved #3, superseding #2\n"},
		{[]string{"recall", "port"}, ""},
	} {
		if code, out, errOut := runIn(t, dir, step.args...); code != exitOK || out != step.out {
			t.Errorf("%q: %d %q %q, want %q", step.args, code, out, errOut, step.out)
		}
	}
	code, out, errOut := runIn(t, dir, "remember", "--supersedes", "1", "something else")
	if code != exitError || out != "" || !strings.Contains(errOut, "not found") {
		t.Errorf("superseded twice: %d %q %q", code, out, errOut)
	}
}

func TestFiles(t *testing.T) {
	isolate(t)
	dir := t.TempDir()
	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("a.go", "one")
	write("b.go", "two")

	if code, out, errOut := runIn(t, dir, "remember", "--file", "a.go", "--file", "b.go", "port is 80"); code != exitOK || out != "saved #1\n" {
		t.Fatalf("remember: %d %q %q", code, out, errOut)
	}
	write("a.go", "changed")
	const want = "#1 [fact, may be stale] port is 80\n    files: a.go (changed), b.go\n"
	if code, out, errOut := runIn(t, dir, "recall", "--id", "1"); code != exitOK || out != want {
		t.Errorf("recall: %d %q %q, want %q", code, out, errOut, want)
	}
	if code, out, errOut := runIn(t, dir, "remember", "--global", "--file", "a.go", "everywhere"); code != exitError || out != "" || errOut == "" {
		t.Errorf("global with a file: %d %q %q", code, out, errOut)
	}
}

func TestDigest(t *testing.T) {
	isolate(t)
	mine, other := t.TempDir(), t.TempDir()
	for _, step := range []struct {
		dir  string
		args []string
	}{
		{mine, []string{"remember", "the server port is 80"}},
		{mine, []string{"remember", "--supersedes", "1", "the server port is 8080"}},
		{other, []string{"remember", "token of the other project"}},
	} {
		if code, _, errOut := runIn(t, step.dir, step.args...); code != exitOK {
			t.Fatalf("%q: %d %q", step.args, code, errOut)
		}
	}

	code, out, errOut := runIn(t, mine, "digest")
	header, entries, _ := strings.Cut(out, "\n")
	if code != exitOK || errOut != "" || !strings.HasPrefix(header, "inktrace: ") {
		t.Fatalf("digest: %d %q %q", code, out, errOut)
	}
	if want := "#2 [fact] the server port is 8080\n"; entries != want {
		t.Errorf("entries: %q, want %q", entries, want)
	}
	if code, out, errOut := runIn(t, t.TempDir(), "digest"); code != exitOK || !strings.Contains(out, "remember tool") || strings.Count(out, "\n") != 1 || errOut != "" {
		t.Errorf("unknown folder: %d %q %q", code, out, errOut)
	}
}

func TestList(t *testing.T) {
	isolate(t)
	dir := t.TempDir()
	if code, out, errOut := runIn(t, dir, "list"); code != exitOK || out != "" || errOut != "no memories found\n" {
		t.Errorf("empty list: %d %q %q", code, out, errOut)
	}
	for _, args := range [][]string{
		{"remember", "the server port is 8080"},
		{"remember", "--kind", "gotcha", "tests need docker"},
	} {
		if code, _, errOut := runIn(t, dir, args...); code != exitOK {
			t.Fatalf("%q: %d %q", args, code, errOut)
		}
	}
	gotcha := "#2 [gotcha] tests need docker\n"
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"list"}, gotcha + "#1 [fact] the server port is 8080\n"},
		{[]string{"list", "--kind", "gotcha"}, gotcha},
	} {
		if code, out, errOut := runIn(t, dir, tc.args...); code != exitOK || out != tc.want || errOut != "" {
			t.Errorf("%q: %d %q %q, want %q", tc.args, code, out, errOut, tc.want)
		}
	}
}

func TestListStale(t *testing.T) {
	isolate(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "a.go")
	write := func(content string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	check := func(step, wantOut, wantErr string, args ...string) {
		t.Helper()
		if code, out, errOut := runIn(t, dir, args...); code != exitOK || out != wantOut || errOut != wantErr {
			t.Errorf("%s: %d %q %q, want %q %q", step, code, out, errOut, wantOut, wantErr)
		}
	}
	const none = "no stale memories found\n"
	const stale = "#1 [fact, may be stale] port is 80\n    files: a.go (changed)\n"
	save := []string{"remember", "--file", "a.go", "port is 80"}

	write("one")
	for _, args := range [][]string{save, {"remember", "tests need docker"}} {
		if code, _, errOut := runIn(t, dir, args...); code != exitOK {
			t.Fatalf("%q: %d %q", args, code, errOut)
		}
	}
	check("nothing stale", "", none, "list", "--stale")
	write("two")
	check("after an edit", stale, "", "list", "--stale")
	check("another kind", "", none, "list", "--stale", "--kind", "gotcha")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	check("after deleting", stale, "", "list", "--stale")

	write("two")
	if code, _, errOut := runIn(t, dir, save...); code != exitOK {
		t.Fatalf("save again: %d %q", code, errOut)
	}
	check("saved again", "", none, "list", "--stale")

	if code, out, errOut := runIn(t, dir, "recall", "--stale", "port"); code != exitUsage || out != "" || errOut == "" {
		t.Errorf("recall --stale: %d %q %q", code, out, errOut)
	}
}

func TestConfirm(t *testing.T) {
	isolate(t)
	dir, other := t.TempDir(), t.TempDir()
	sub := filepath.Join(dir, "sub")
	if err := os.Mkdir(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "a.go")
	write := func(content string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("one")
	// A commit, so that the entry has provenance to keep.
	commit := func() {
		t.Helper()
		args := []string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.com",
			"commit", "-q", "--allow-empty", "-m", "c"}
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git commit: %v: %s", err, out)
		}
	}
	if out, err := exec.Command("git", "init", "-q", dir).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}
	commit()
	ok := func(from string, args ...string) string {
		t.Helper()
		code, out, errOut := runIn(t, from, args...)
		if code != exitOK {
			t.Fatalf("%q: %d %q %q", args, code, out, errOut)
		}
		return out
	}
	fails := func(from, id string) {
		t.Helper()
		code, out, errOut := runIn(t, from, "confirm", id)
		if code != exitError || out != "" || !strings.Contains(errOut, "confirm #"+id+": ") {
			t.Errorf("confirm %s: %d %q %q", id, code, out, errOut)
		}
	}

	ok(dir, "remember", "--kind", "gotcha", "--file", "a.go", "port is 80")
	before := ok(dir, "recall", "--id", "1")
	if !strings.Contains(before, "commit") {
		t.Fatalf("no commit recorded: %q", before)
	}
	write("two")
	commit()
	fails(other, "1")
	if got := ok(sub, "confirm", "#1"); got != "confirmed #1\n" {
		t.Errorf("confirm: %q", got)
	}
	if got := ok(dir, "list", "--stale"); got != "" {
		t.Errorf("list --stale: %q", got)
	}
	if got := ok(dir, "recall", "--id", "1"); got != before {
		t.Errorf("recall: %q, want %q", got, before)
	}

	write("three")
	if got := ok(dir, "list", "--stale"); !strings.Contains(got, "may be stale") {
		t.Errorf("after another edit: %q", got)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	fails(dir, "1")
	if got := ok(dir, "list", "--stale"); !strings.Contains(got, "may be stale") {
		t.Errorf("after a failed confirm: %q", got)
	}

	ok(dir, "remember", "--supersedes", "1", "port is 8080")
	fails(dir, "1")
}

func TestPrune(t *testing.T) {
	isolate(t)
	one, two, broken := t.TempDir(), t.TempDir(), t.TempDir()
	// Project detection fails here, and prune must not need it.
	if err := os.WriteFile(filepath.Join(broken, ".git"), []byte("gitdir: missing\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct {
		dir  string
		args []string
	}{
		{one, []string{"remember", "the server port is 80"}},
		{one, []string{"remember", "--supersedes", "1", "the server port is 8080"}},
		{two, []string{"remember", "tests need docker"}},
		{two, []string{"remember", "--supersedes", "3", "tests need podman"}},
	} {
		if code, _, errOut := runIn(t, step.dir, step.args...); code != exitOK {
			t.Fatalf("%q: %d %q", step.args, code, errOut)
		}
	}

	for _, step := range []struct {
		args []string
		want string
	}{
		{[]string{"prune", "--dry-run"}, "would prune 2 superseded entries\n"},
		{[]string{"prune"}, "pruned 2 superseded entries\n"},
		{[]string{"prune"}, "pruned 0 superseded entries\n"},
	} {
		if code, out, errOut := runIn(t, broken, step.args...); code != exitOK || out != step.want {
			t.Errorf("%q: %d %q %q, want %q", step.args, code, out, errOut, step.want)
		}
	}
	if code, out, errOut := runIn(t, one, "recall", "port"); code != exitOK || out != "#2 [fact] the server port is 8080\n" {
		t.Errorf("recall: %d %q %q", code, out, errOut)
	}
}

func TestUsage(t *testing.T) {
	isolate(t)
	dir, broken := t.TempDir(), t.TempDir()
	// Project detection fails here, and usage must not need it.
	if err := os.WriteFile(filepath.Join(broken, ".git"), []byte("gitdir: missing\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, out, errOut := runIn(t, broken, "usage"); code != exitOK || out != "" || errOut != "no usage recorded\n" {
		t.Errorf("empty: %d %q %q", code, out, errOut)
	}
	// The first digest runs on an empty database. A CLI save is not logged.
	for _, args := range [][]string{{"digest"}, {"remember", "tests need docker"}, {"digest"}} {
		if code, _, errOut := runIn(t, dir, args...); code != exitOK {
			t.Fatalf("%q: %d %q", args, code, errOut)
		}
	}
	code, out, errOut := runIn(t, broken, "usage")
	if code != exitOK || errOut != "" {
		t.Errorf("usage: %d %q %q", code, out, errOut)
	}
	for _, part := range []string{"\ndigest: 2 times,", ", without memories in 1\n", "\nsaves by agents: 0 new, 0 duplicate, 0 superseding\n"} {
		if !strings.Contains(out, part) {
			t.Errorf("usage: %q, want %q in it", out, part)
		}
	}
}

func TestProjectLink(t *testing.T) {
	root := isolate(t)
	before, after := filepath.Join(root, "before"), filepath.Join(root, "after")
	for _, dir := range []string{before, after} {
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for _, step := range []struct{ dir, text string }{{before, "old port"}, {after, "new port"}} {
		if code, _, errOut := runIn(t, step.dir, "remember", step.text); code != exitOK {
			t.Fatalf("remember: %d %q", code, errOut)
		}
	}
	refused := func(want string, args ...string) {
		t.Helper()
		code, out, errOut := runIn(t, after, args...)
		if code != exitError || out != "" || !strings.Contains(errOut, want) {
			t.Errorf("%q: %d %q %q, want an error with %q", args, code, out, errOut, want)
		}
	}
	refused("still exists", "project", "link", "--merge", before)
	if err := os.RemoveAll(before); err != nil {
		t.Fatal(err)
	}
	refused("--merge", "project", "link", before)

	// The old path is given relative, and reported as typed.
	want := "linked to the project of ../before, moved 1 memories\n"
	if code, out, errOut := runIn(t, after, "project", "link", "--merge", "../before"); code != exitOK || out != want {
		t.Errorf("merge: %d %q %q, want %q", code, out, errOut, want)
	}
	want = "#2 [fact] new port\n#1 [fact] old port\n"
	if code, out, errOut := runIn(t, after, "recall", "port"); code != exitOK || len(out) != len(want) ||
		!strings.Contains(out, "old port") || !strings.Contains(out, "new port") {
		t.Errorf("recall: %d %q %q", code, out, errOut)
	}

	moved := filepath.Join(root, "moved")
	if err := os.Rename(after, moved); err != nil {
		t.Fatal(err)
	}
	want = "linked to the project of " + after + "\n"
	if code, out, errOut := runIn(t, moved, "project", "link", after); code != exitOK || out != want {
		t.Errorf("link: %d %q %q, want %q", code, out, errOut, want)
	}
}

func TestProjectForget(t *testing.T) {
	// The report names the resolved path; macOS's temp folder is behind a symlink.
	root, err := filepath.EvalSymlinks(isolate(t))
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "gone")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"remember", "old port"}, {"remember", "--supersedes", "1", "new port"}} {
		if code, _, errOut := runIn(t, dir, args...); code != exitOK {
			t.Fatalf("%q: %d %q", args, code, errOut)
		}
	}
	report := fmt.Sprintf(" 1 memories and 1 superseded entries of:\n  %q\n", dir)

	code, out, errOut := runIn(t, root, "project", "forget", dir)
	if code != exitError || out != "would erase"+report || errOut != "inktrace: nothing erased; add --yes to erase it\n" {
		t.Errorf("without --yes: %d %q %q", code, out, errOut)
	}
	if code, out, errOut := runIn(t, dir, "recall", "port"); code != exitOK || !strings.Contains(out, "new port") {
		t.Errorf("recall: %d %q %q, want the memory intact", code, out, errOut)
	}

	code, out, errOut = runIn(t, root, "project", "forget", "--yes", dir)
	if code != exitOK || out != "erased"+report || errOut != "" {
		t.Errorf("with --yes: %d %q %q", code, out, errOut)
	}
	if code, out, errOut := runIn(t, root, "projects"); code != exitOK || strings.Contains(out, dir) {
		t.Errorf("projects: %d %q %q, want the project gone", code, out, errOut)
	}
}

func TestVersion(t *testing.T) {
	root := isolate(t)
	want := "inktrace " + version.String() + "\n"
	for _, arg := range []string{"version", "--version"} {
		if code, out, errOut := runIn(t, root, arg); code != exitOK || out != want || errOut != "" {
			t.Errorf("%s: %d %q %q, want %q", arg, code, out, errOut, want)
		}
	}
	if _, err := os.Stat(os.Getenv("INKTRACE_DB")); !os.IsNotExist(err) {
		t.Errorf("version opened the database: %v", err)
	}
}

func TestErrors(t *testing.T) {
	root := isolate(t)
	for _, tt := range []struct {
		args []string
		code int
	}{
		{nil, exitUsage},
		{[]string{"compact"}, exitUsage},
		{[]string{"version", "extra"}, exitUsage},
		{[]string{"--version", "extra"}, exitUsage},
		{[]string{"prune", "here"}, exitUsage},
		{[]string{"export"}, exitUsage},
		{[]string{"export", "a", "b"}, exitUsage},
		{[]string{"export", "--dry-run", "a"}, exitUsage},
		{[]string{"import"}, exitUsage},
		{[]string{"import", "a", "--dry-run"}, exitUsage},
		{[]string{"import", "nowhere"}, exitError},
		{[]string{"project"}, exitUsage},
		{[]string{"project", "list"}, exitUsage},
		{[]string{"project", "link"}, exitUsage},
		{[]string{"project", "link", "a", "b"}, exitUsage},
		{[]string{"project", "link", "a", "--merge"}, exitUsage},
		{[]string{"project", "link", "--global", "a"}, exitUsage},
		{[]string{"project", "link", "nowhere"}, exitError},
		{[]string{"project", "forget"}, exitUsage},
		{[]string{"project", "forget", "a", "b"}, exitUsage},
		{[]string{"project", "forget", "a", "--yes"}, exitUsage},
		{[]string{"project", "forget", "--merge", "a"}, exitUsage},
		{[]string{"project", "link", "--yes", "a"}, exitUsage},
		{[]string{"project", "forget", "nowhere"}, exitError},
		{[]string{"projects", "extra"}, exitUsage},
		{[]string{"prune", "--global"}, exitUsage},
		{[]string{"forget", "--dry-run", "1"}, exitUsage},
		{[]string{"mcp", "here"}, exitUsage},
		{[]string{"mcp", "--kind", "fact"}, exitUsage},
		{[]string{"digest", "here"}, exitUsage},
		{[]string{"doctor", "here"}, exitUsage},
		{[]string{"doctor", "--global"}, exitUsage},
		{[]string{"usage", "here"}, exitUsage},
		{[]string{"usage", "--dry-run"}, exitUsage},
		{[]string{"digest", "--kind", "fact"}, exitUsage},
		{[]string{"list", "here"}, exitUsage},
		{[]string{"list", "--kind", "nope"}, exitError},
		{[]string{"setup"}, exitUsage},
		{[]string{"setup", "cursor"}, exitUsage},
		{[]string{"setup", "claude", "codex"}, exitUsage},
		{[]string{"setup", "--global", "claude"}, exitUsage},
		{[]string{"setup", "claude", "--remove"}, exitUsage},
		{[]string{"setup", "--remove"}, exitUsage},
		{[]string{"setup", "--remove", "cursor"}, exitUsage},
		{[]string{"doctor", "--remove"}, exitUsage},
		{[]string{"confirm"}, exitUsage},
		{[]string{"confirm", "1", "2"}, exitUsage},
		{[]string{"confirm", "one"}, exitUsage},
		{[]string{"confirm", "0"}, exitUsage},
		{[]string{"confirm", "1"}, exitError},
		{[]string{"forget"}, exitUsage},
		{[]string{"forget", "1", "2"}, exitUsage},
		{[]string{"forget", "one"}, exitUsage},
		{[]string{"forget", "0"}, exitUsage},
		{[]string{"forget", "##1"}, exitUsage},
		{[]string{"forget", "1"}, exitError},
		{[]string{"remember"}, exitUsage},
		{[]string{"recall", "--global", "x"}, exitUsage},
		{[]string{"recall", "--all-projects"}, exitUsage},
		{[]string{"recall", "--all-projects", "--id", "1", "x"}, exitUsage},
		{[]string{"recall", "--all-projects", "--id", "1"}, exitError},
		{[]string{"forget", "--all-projects", "1"}, exitUsage},
		{[]string{"remember", "--all-projects", "x"}, exitUsage},
		{[]string{"digest", "--all-projects"}, exitUsage},
		{[]string{"recall", "--id"}, exitUsage},
		{[]string{"recall", "--id", "0"}, exitUsage},
		{[]string{"recall", "--id", "one"}, exitUsage},
		{[]string{"recall", "--id", "1", "x"}, exitUsage},
		{[]string{"recall", "--id", "1"}, exitError},
		{[]string{"forget", "--id", "1"}, exitUsage},
		{[]string{"forget", "--global", "1"}, exitUsage},
		{[]string{"digest", "--global"}, exitUsage},
		{[]string{"mcp", "--global"}, exitUsage},
		{[]string{"remember", "text", "--kind", "fact"}, exitUsage},
		{[]string{"recall", "--kind", "fact", "x"}, exitUsage},
		{[]string{"recall", "--supersedes", "1", "x"}, exitUsage},
		{[]string{"remember", "--supersedes", "one", "x"}, exitUsage},
		{[]string{"remember", "--supersedes", "0", "x"}, exitUsage},
		{[]string{"remember", "--kind", "nope", "x"}, exitError},
		{[]string{"remember", " "}, exitError},
	} {
		code, out, errOut := runIn(t, root, tt.args...)
		if code != tt.code || out != "" || errOut == "" {
			t.Errorf("%q: %d %q %q, want code %d", tt.args, code, out, errOut, tt.code)
		}
	}
	if code, out, _ := runIn(t, root, "help"); code != exitOK || out != usage {
		t.Errorf("help: %d %q", code, out)
	}
}

func TestDoctor(t *testing.T) {
	// The fake agents find the server or not by a variable; the hooks are files.
	const agent = `#!/bin/sh
if [ -n "$NO_SERVER" ]; then echo "No MCP server named 'inktrace' found." >&2; exit 1; fi
`
	const hooked = `{"hooks":{"SessionStart":[{"hooks":[{"type":"command","command":"inktrace digest"}]}]}}`
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	root := isolate(t)
	bin, dir := t.TempDir(), t.TempDir()
	if err := os.Symlink(git, filepath.Join(bin, "git")); err != nil {
		t.Fatal(err)
	}
	write := func(path, content string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(bin, "claude"), agent)
	write(filepath.Join(bin, "codex"), agent)
	inktrace := filepath.Join(bin, "inktrace")
	write(inktrace, "#!/bin/sh\necho 'inktrace "+version.String()+"'\n")
	t.Setenv("PATH", bin)

	claudeHooks := filepath.Join(root, "home", ".claude", "settings.json")
	codexHooks := filepath.Join(root, "home", ".codex", "hooks.json")
	check := func(name string, code int, want ...string) {
		t.Helper()
		gotCode, out, errOut := runIn(t, dir, "doctor")
		if gotCode != code || errOut != "" {
			t.Errorf("%s: %d %q %q, want code %d", name, gotCode, out, errOut, code)
		}
		for _, line := range want {
			if !strings.Contains(out, line) {
				t.Errorf("%s: %q lacks %q", name, out, line)
			}
		}
	}

	t.Setenv("NO_SERVER", "1")
	check("none connected", exitError,
		"note     claude: not connected; to use it, run `inktrace setup claude`\n",
		"note     codex: not connected; to use it, run `inktrace setup codex`\n",
		"problem  agents: none connected")

	t.Setenv("NO_SERVER", "")
	write(claudeHooks, hooked)
	write(codexHooks, hooked)
	project, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	check("all ok", exitOK,
		"ok       inktrace: "+inktrace+" ("+version.String()+")\n",
		"ok       database: "+filepath.Join(root, "t.db")+"\n",
		"ok       project: "+project+", no memories yet\n",
		"ok       claude: MCP server and session-start hook\n",
		"ok       codex: MCP server and session-start hook\n",
		"note     codex: it skips a hook")

	t.Setenv("NO_SERVER", "1")
	check("hook only", exitError, "problem  claude: no MCP server; run `inktrace setup claude`\n")
	t.Setenv("NO_SERVER", "")

	if err := os.Remove(codexHooks); err != nil {
		t.Fatal(err)
	}
	check("server only", exitError,
		"problem  codex: no session-start hook in "+codexHooks+"; run `inktrace setup codex`\n")

	write(codexHooks, "{")
	write(inktrace, "#!/bin/sh\necho 'inktrace v0.0.0-other'\n")
	check("malformed hook file", exitError,
		"problem  codex: "+codexHooks+": ",
		"ok       claude: ",
		"note     inktrace: "+inktrace+" is v0.0.0-other")
}

func TestSetup(t *testing.T) {
	root := isolate(t)
	bin := t.TempDir()
	for _, name := range []string{"codex", "inktrace"} {
		// The fake codex says the server is already registered, and removes it
		// unless NO_SERVER is set.
		script := "#!/bin/sh\nif [ -n \"$NO_SERVER\" ]; then echo \"No MCP server named 'inktrace' found.\"; fi\n"
		if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin)

	hookFile := filepath.Join(root, "home", ".codex", "hooks.json")
	for _, hook := range []string{"added to", "already there in"} {
		want := "MCP server: already there\nsession-start hook: " + hook + " " + hookFile + "\n" + codexNotes
		if code, out, errOut := runIn(t, root, "setup", "codex"); code != exitOK || out != want || errOut != "" {
			t.Errorf("setup: %d %q %q, want %q", code, out, errOut, want)
		}
	}
	for _, tt := range []struct{ noServer, server, hook string }{
		{"", "removed", "removed from"},
		{"1", "not there", "not in"},
	} {
		t.Setenv("NO_SERVER", tt.noServer)
		want := "MCP server: " + tt.server + "\nsession-start hook: " + tt.hook + " " + hookFile + "\n"
		if code, out, errOut := runIn(t, root, "setup", "--remove", "codex"); code != exitOK || out != want || errOut != "" {
			t.Errorf("setup --remove: %d %q %q, want %q", code, out, errOut, want)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "t.db")); !os.IsNotExist(err) {
		t.Errorf("setup opened the database: %v", err)
	}
	if code, out, errOut := runIn(t, root, "setup", "claude"); code != exitError || out != "" || errOut == "" {
		t.Errorf("no claude: %d %q %q", code, out, errOut)
	}
}

func TestDefaultDatabasePath(t *testing.T) {
	root := isolate(t)
	t.Setenv("INKTRACE_DB", "")
	if code, _, errOut := runIn(t, root, "remember", "x"); code != 0 {
		t.Fatalf("%d %q", code, errOut)
	}
	if _, err := os.Stat(filepath.Join(root, "home", ".local", "share", "inktrace", "inktrace.db")); err != nil {
		t.Error(err)
	}
}

func TestMCPExitsWhenInputCloses(t *testing.T) {
	root := isolate(t)
	empty, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	stdin := os.Stdin
	os.Stdin = empty
	t.Cleanup(func() {
		os.Stdin = stdin
		empty.Close()
	})
	if code, out, errOut := runIn(t, root, "mcp"); code != exitOK || out != "" || errOut != "" {
		t.Errorf("mcp: %d %q %q", code, out, errOut)
	}
}

func TestExportAndImport(t *testing.T) {
	root := isolate(t)
	// Project detection fails here, and export and import must not need it.
	broken := t.TempDir()
	if err := os.WriteFile(filepath.Join(broken, ".git"), []byte("gitdir: missing\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(root, "export.json")
	want := func(dir string, code int, stdout, stderr string, args ...string) {
		t.Helper()
		gotCode, out, errOut := runIn(t, dir, args...)
		if gotCode != code || out != stdout || errOut != stderr {
			t.Errorf("%q: %d %q %q, want %d %q %q", args, gotCode, out, errOut, code, stdout, stderr)
		}
	}
	git := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %q: %v: %s", args, err, out)
		}
	}
	plain := filepath.Join(root, "plain")
	if err := os.Mkdir(plain, 0o700); err != nil {
		t.Fatal(err)
	}
	cloned, clone := filepath.Join(root, "cloned"), filepath.Join(root, "clone")
	for _, dir := range []string{cloned, clone} {
		git("init", "-q", dir)
		git("-C", dir, "remote", "add", "origin", "https://example.com/team/app.git")
	}

	want(broken, exitOK, "", "no memories to export\n", "export", file)
	want(plain, exitOK, "saved #1\n", "", "remember", "plain port is 80")
	want(cloned, exitOK, "saved #2\n", "", "remember", "cloned port is 90")
	want(broken, exitOK, "exported 2 memories to "+file+"\n", "", "export", file)

	// The other machine does not have the project without a remote.
	if err := os.RemoveAll(plain); err != nil {
		t.Fatal(err)
	}
	moved := filepath.Join(root, "moved")
	if err := os.Mkdir(moved, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("INKTRACE_DB", filepath.Join(root, "second.db"))
	want(broken, exitOK, "would import 2 memories, 0 already here, 0 superseded\n", "", "import", "--dry-run", file)
	want(broken, exitOK, "imported 2 memories, 0 already here, 0 superseded\n", "", "import", file)
	want(broken, exitOK, "imported 0 memories, 2 already here, 0 superseded\n", "", "import", file)

	want(moved, exitOK, "linked to the project of "+plain+"\n", "", "project", "link", plain)
	for _, step := range []struct{ dir, has string }{{moved, "plain port is 80"}, {clone, "cloned port is 90"}} {
		code, out, errOut := runIn(t, step.dir, "recall", "port")
		if code != exitOK || !strings.Contains(out, step.has) || strings.Count(out, "\n") != 1 {
			t.Errorf("recall in %s: %d %q %q, want only %q", step.dir, code, out, errOut, step.has)
		}
	}
}

func TestImportSkippedProject(t *testing.T) {
	root := isolate(t)
	file := filepath.Join(root, "export.json")
	// The two uids are each in a different local project.
	one, two := t.TempDir(), t.TempDir()
	for _, dir := range []string{one, two} {
		if code, _, errOut := runIn(t, dir, "remember", "port of "+dir); code != exitOK {
			t.Fatalf("remember: %d %q", code, errOut)
		}
	}
	if code, _, errOut := runIn(t, root, "export", file); code != exitOK {
		t.Fatalf("export: %d %q", code, errOut)
	}
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var e memory.Export
	if err := json.Unmarshal(data, &e); err != nil {
		t.Fatal(err)
	}
	e.Projects[0].Memories = append(e.Projects[0].Memories, e.Projects[1].Memories...)
	e.Projects = e.Projects[:1]
	e.Global = []memory.ExportedMemory{{UID: "g", Kind: "fact", Content: "global port", CreatedAt: 1}}
	if data, err = json.Marshal(e); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, data, 0o600); err != nil {
		t.Fatal(err)
	}

	code, out, errOut := runIn(t, root, "import", file)
	want := "imported 1 memories, 0 already here, 0 superseded\n"
	wantErr := fmt.Sprintf("inktrace: skipped project %q, 2 memories: cannot tell which project it is\n",
		e.Projects[0].Aliases[0].Value)
	if code != exitError || out != want || errOut != wantErr {
		t.Errorf("import: %d %q %q, want %q %q", code, out, errOut, want, wantErr)
	}
}

func TestSeed(t *testing.T) {
	isolate(t)
	dir := t.TempDir()

	if code, out, errOut := runIn(t, dir, "seed"); code != 0 || out != memory.SeedText || errOut != "" {
		t.Errorf("seed: %d %q %q", code, out, errOut)
	}
	if code, out, errOut := runIn(t, dir, "seed", "now"); code != 2 || out != "" || !strings.Contains(errOut, "seed takes no arguments") {
		t.Errorf("seed now: %d %q %q", code, out, errOut)
	}
	if _, err := os.Stat(os.Getenv("INKTRACE_DB")); !os.IsNotExist(err) {
		t.Errorf("seed touched the database: %v", err)
	}
}

func TestSeedHint(t *testing.T) {
	isolate(t)
	t.Chdir(t.TempDir())

	// The null device stands in for a terminal: both are character devices.
	device, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer device.Close()
	file, err := os.Create("seed.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()

	for _, test := range []struct {
		name   string
		stdout *os.File
		want   string
	}{
		{"terminal", device, seedHint},
		{"file", file, ""},
	} {
		var errOut strings.Builder
		if code := Run(t.Context(), []string{"seed"}, test.stdout, &errOut); code != 0 || errOut.String() != test.want {
			t.Errorf("%s: %d %q, want %q", test.name, code, errOut.String(), test.want)
		}
	}
}
