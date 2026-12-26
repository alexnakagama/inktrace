package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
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

func TestErrors(t *testing.T) {
	root := isolate(t)
	for _, tt := range []struct {
		args []string
		code int
	}{
		{nil, exitUsage},
		{[]string{"forget", "1"}, exitUsage},
		{[]string{"remember"}, exitUsage},
		{[]string{"remember", "text", "--kind", "fact"}, exitUsage},
		{[]string{"recall", "--kind", "fact", "x"}, exitUsage},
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
