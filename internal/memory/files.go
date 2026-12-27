package memory

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"unicode"
	"unicode/utf8"
)

// Limits on the files a memory names.
const (
	maxFiles         = 5
	maxFileBytes     = 1 << 20
	maxFilePathChars = 200
)

// File is a file a memory is about, as it was when the memory was saved.
type File struct {
	// Path is relative to the project root, with forward slashes.
	Path string `json:"path"`
	// Hash is the SHA-256 of the content, in hex.
	Hash string `json:"hash"`
}

var (
	errNotRegular = errors.New("not a regular file")
	errTooLarge   = fmt.Errorf("larger than %d bytes", maxFileBytes)
)

// hashFiles hashes the files at paths, which must be regular files inside root.
// Relative paths start at dir.
func hashFiles(root, dir string, paths []string) ([]File, error) {
	if err := checkFileCount(len(paths)); err != nil {
		return nil, err
	}
	if len(paths) == 0 {
		return nil, nil
	}
	root, err := resolvePath(root)
	if err != nil {
		return nil, fmt.Errorf("project root: %w", err)
	}
	r, err := os.OpenRoot(root)
	if err != nil {
		return nil, fmt.Errorf("project root: %w", err)
	}
	defer r.Close()

	files := make([]File, 0, len(paths))
	for _, p := range paths {
		f, err := hashFile(r, root, dir, p)
		if err != nil {
			return nil, fmt.Errorf("file %q: %w", p, err)
		}
		if hasPath(files, f.Path) {
			return nil, fmt.Errorf("file %q: given twice", p)
		}
		files = append(files, f)
	}
	return files, nil
}

func hashFile(r *os.Root, root, dir, path string) (File, error) {
	if path == "" {
		return File{}, errors.New("empty path")
	}
	if err := checkPathText(path); err != nil {
		return File{}, err
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(dir, path)
	}
	path, err := resolvePath(path)
	if err != nil {
		return File{}, err
	}
	rel, err := filepath.Rel(root, path)
	if err != nil || !filepath.IsLocal(rel) {
		return File{}, errors.New("outside the project")
	}
	// The stored path is the resolved one, which a symlink can make different.
	stored := filepath.ToSlash(rel)
	if err := checkStoredPath(stored); err != nil {
		return File{}, err
	}
	hash, err := hashContent(r, rel)
	if err != nil {
		return File{}, err
	}
	return File{Path: stored, Hash: hash}, nil
}

func checkFileCount(n int) error {
	if n > maxFiles {
		return fmt.Errorf("%d files given; the limit is %d", n, maxFiles)
	}
	return nil
}

func hasPath(files []File, path string) bool {
	return slices.ContainsFunc(files, func(f File) bool { return f.Path == path })
}

// checkStoredPath checks a path in the form it is stored in.
func checkStoredPath(path string) error {
	if err := checkPathText(path); err != nil {
		return err
	}
	if utf8.RuneCountInString(path) > maxFilePathChars {
		return fmt.Errorf("path is longer than %d characters", maxFilePathChars)
	}
	return nil
}

// checkPathText rejects what could not be stored or printed on one line.
func checkPathText(path string) error {
	if !utf8.ValidString(path) || strings.ContainsFunc(path, unicode.IsControl) {
		return errors.New("path has control characters or is not valid UTF-8")
	}
	return nil
}

func resolvePath(path string) (string, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(path)
}

func hashContent(r *os.Root, name string) (string, error) {
	// Checked before opening, because opening a FIFO blocks.
	info, err := r.Stat(name)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", errNotRegular
	}
	if info.Size() > maxFileBytes {
		return "", errTooLarge
	}
	f, err := r.Open(name)
	if err != nil {
		return "", err
	}
	defer f.Close()

	sum := sha256.New()
	// One byte more than the limit shows that the file grew past it.
	n, err := io.Copy(sum, io.LimitReader(f, maxFileBytes+1))
	if err != nil {
		return "", err
	}
	if n > maxFileBytes {
		return "", errTooLarge
	}
	return hex.EncodeToString(sum.Sum(nil)), nil
}

// changed reports whether the file in root no longer has the content that was
// hashed. A deleted file has changed; one that cannot be read has not, as
// nothing is known about it.
func changed(root string, f File) bool {
	// Without a hash there is nothing to compare with.
	if f.Hash == "" {
		return false
	}
	r, err := os.OpenRoot(root)
	if err != nil {
		return false
	}
	defer r.Close()

	hash, err := hashContent(r, filepath.FromSlash(f.Path))
	switch {
	case err == nil:
		return hash != f.Hash
	// ENOTDIR means a folder of the path is now a file. A file that is now
	// something else, or too large to have been hashed, has changed too.
	case errors.Is(err, fs.ErrNotExist), errors.Is(err, syscall.ENOTDIR),
		errors.Is(err, errNotRegular), errors.Is(err, errTooLarge):
		return true
	}
	return false
}
