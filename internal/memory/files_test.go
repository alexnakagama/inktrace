package memory

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestFilesAreHashedRelativeToRoot(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "a.go"), "abc")
	writeFile(t, filepath.Join(root, "sub", "b.go"), "")
	if err := os.Symlink(filepath.Join(root, "a.go"), filepath.Join(root, "sub", "link")); err != nil {
		t.Fatal(err)
	}

	got, err := hashFiles(root, filepath.Join(root, "sub"), []string{"b.go", "link"})
	if err != nil {
		t.Fatal(err)
	}
	want := []File{
		{"sub/b.go", "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"},
		{"a.go", "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"},
	}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("files = %v, want %v", got, want)
	}

	got, err = hashFiles(root, t.TempDir(), []string{filepath.Join(root, "a.go")})
	if err != nil || len(got) != 1 || got[0] != want[1] {
		t.Errorf("absolute path: files = %v, error = %v", got, err)
	}
}

func TestFilesRejected(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(root, "a.go"), "abc")
	writeFile(t, filepath.Join(root, "full"), strings.Repeat("a", maxFileBytes))
	writeFile(t, filepath.Join(root, "big"), strings.Repeat("a", maxFileBytes+1))
	writeFile(t, filepath.Join(root, "new\nline"), "x")
	long := strings.Repeat("d", 100) + "/" + strings.Repeat("f", 100)
	writeFile(t, filepath.Join(root, long), "x")
	writeFile(t, filepath.Join(outside, "secret"), "x")
	if err := os.Symlink(filepath.Join(outside, "secret"), filepath.Join(root, "out")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("new\nline", filepath.Join(root, "to-newline")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("a.go", filepath.Join(root, "again")); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(filepath.Join(root, "fifo"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := hashFiles(root, root, []string{"full"}); err != nil {
		t.Errorf("file at the size limit: %v", err)
	}
	tests := []struct {
		name  string
		paths []string
	}{
		{"missing", []string{"nope"}},
		{"empty path", []string{""}},
		{"folder", []string{"."}},
		{"fifo", []string{"fifo"}},
		{"too large", []string{"big"}},
		{"outside", []string{filepath.Join(outside, "secret")}},
		{"symlink outside", []string{"out"}},
		{"control character", []string{"new\nline"}},
		{"symlink to control character", []string{"to-newline"}},
		{"long path", []string{long}},
		{"twice", []string{"a.go", "./a.go"}},
		{"twice through a symlink", []string{"a.go", "again"}},
		{"too many", []string{"1", "2", "3", "4", "5", "6"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got, err := hashFiles(root, root, tt.paths); err == nil {
				t.Errorf("files = %v, want an error", got)
			}
		})
	}
}

func TestFilesChanged(t *testing.T) {
	tests := []struct {
		name string
		do   func(path string) error
		want bool
	}{
		{"same", func(string) error { return nil }, false},
		{"rewritten with the same content", func(p string) error { return os.WriteFile(p, []byte("abc"), 0o600) }, false},
		{"edited", func(p string) error { return os.WriteFile(p, []byte("abd"), 0o600) }, true},
		{"deleted", os.Remove, true},
		{"folder deleted", func(p string) error { return os.RemoveAll(filepath.Dir(p)) }, true},
		{"folder is now a file", func(p string) error {
			if err := os.RemoveAll(filepath.Dir(p)); err != nil {
				return err
			}
			return os.WriteFile(filepath.Dir(p), nil, 0o600)
		}, true},
		{"now a fifo", func(p string) error {
			if err := os.Remove(p); err != nil {
				return err
			}
			return syscall.Mkfifo(p, 0o600)
		}, true},
		{"grown past the limit", func(p string) error { return os.Truncate(p, maxFileBytes+1) }, true},
		{"unreadable", func(p string) error { return os.Chmod(p, 0) }, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.name == "unreadable" && os.Geteuid() == 0 {
				t.Skip("root can read any file")
			}
			root := t.TempDir()
			path := filepath.Join(root, "sub", "a.go")
			writeFile(t, path, "abc")
			files, err := hashFiles(root, root, []string{"sub/a.go"})
			if err != nil {
				t.Fatal(err)
			}
			if err := tt.do(path); err != nil {
				t.Fatal(err)
			}
			if got := changed(root, files[0]); got != tt.want {
				t.Errorf("changed = %v, want %v", got, tt.want)
			}
		})
	}
}
