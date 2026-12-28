// Package project recognizes which project a directory belongs to.
package project

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// Kinds of alias.
const (
	KindPath   = "path"
	KindGitDir = "git-dir"
	KindOrigin = "origin"
)

// Alias is one name by which a project is known.
type Alias struct {
	Kind  string `json:"kind"`
	Value string `json:"value"`
}

// Detect returns the aliases of the project that contains dir. In a git
// repository these are the common git directory, the worktree root and the
// origin URL without credentials; elsewhere, dir itself. It fails rather than
// guess when git cannot tell.
func Detect(ctx context.Context, dir string) ([]Alias, error) {
	dir, err := resolve(dir)
	if err != nil {
		return nil, fmt.Errorf("detect project: %w", err)
	}
	common, err := git(ctx, dir, "rev-parse", "--path-format=absolute", "--git-common-dir")
	// Other "not a git repository" messages mean a broken repository.
	var failed *gitError
	if errors.As(err, &failed) && strings.Contains(failed.stderr, "not a git repository (or ") {
		return []Alias{{KindPath, dir}}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("detect project: %w", err)
	}
	if common, err = resolve(common); err != nil {
		return nil, fmt.Errorf("detect project: %w", err)
	}
	aliases := []Alias{{KindGitDir, common}}

	// A bare repository, or the inside of a git directory, has no worktree.
	inside, err := git(ctx, dir, "rev-parse", "--is-inside-work-tree")
	if err != nil {
		return nil, fmt.Errorf("detect project: %w", err)
	}
	if inside == "true" {
		top, err := git(ctx, dir, "rev-parse", "--show-toplevel")
		if err == nil {
			top, err = resolve(top)
		}
		if err != nil {
			return nil, fmt.Errorf("detect project: %w", err)
		}
		aliases = append(aliases, Alias{KindPath, top})
	}

	remote, err := git(ctx, dir, "config", "--get", "remote.origin.url")
	// Exit status 1 means there is no origin.
	if errors.As(err, &failed) && failed.code == 1 {
		return aliases, nil
	}
	if err != nil {
		return nil, fmt.Errorf("detect project: %w", err)
	}
	// git reads a relative path from the main worktree, so linked worktrees
	// must do the same to agree.
	base := common
	if filepath.Base(base) == ".git" {
		base = filepath.Dir(base)
	}
	if remote, err = cleanRemote(remote, base); err != nil {
		return nil, fmt.Errorf("detect project: %w", err)
	}
	if remote != "" {
		aliases = append(aliases, Alias{KindOrigin, remote})
	}
	return aliases, nil
}

// Root returns the folder that holds the project's files, from the aliases
// Detect returned: the worktree root, or the folder itself outside git. It
// returns "" for a bare repository, which has no files.
func Root(aliases []Alias) string {
	for _, a := range aliases {
		if a.Kind == KindPath {
			return a.Value
		}
	}
	return ""
}

// MovedPath returns the form Detect gave to path before it was moved or deleted:
// absolute, with symlinks resolved in the deepest parent that still exists. It
// fails if something is still at path.
func MovedPath(path string) (string, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("moved path: %w", err)
	}
	_, err = os.Lstat(path)
	if err == nil {
		return "", fmt.Errorf("moved path: %s still exists", path)
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("moved path: %w", err)
	}
	path, err = resolveParent(path)
	if err != nil {
		return "", fmt.Errorf("moved path: %w", err)
	}
	return path, nil
}

// RecordedPath returns the form Detect gave to path, whether or not anything is
// still there: resolved if it exists, else as MovedPath resolves it.
func RecordedPath(path string) (string, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("recorded path: %w", err)
	}
	resolved, err := filepath.EvalSymlinks(path)
	if errors.Is(err, fs.ErrNotExist) {
		resolved, err = resolveParent(path)
	}
	if err != nil {
		return "", fmt.Errorf("recorded path: %w", err)
	}
	return resolved, nil
}

// resolveParent resolves symlinks in the deepest existing parent of an absolute
// path and keeps the rest as given.
func resolveParent(path string) (string, error) {
	parent, rest := filepath.Dir(path), filepath.Base(path)
	for {
		resolved, err := filepath.EvalSymlinks(parent)
		if err == nil {
			return filepath.Join(resolved, rest), nil
		}
		// The root always exists, so this ends.
		if !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
		parent, rest = filepath.Dir(parent), filepath.Join(filepath.Base(parent), rest)
	}
}

// Head returns the hash of the commit checked out in dir, or "" outside git,
// before the first commit, or if git fails.
func Head(ctx context.Context, dir string) string {
	head, err := git(ctx, dir, "rev-parse", "--verify", "--quiet", "HEAD")
	if err != nil {
		return ""
	}
	return head
}

func resolve(path string) (string, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(path)
}

type gitError struct {
	code   int
	stderr string
}

func (e *gitError) Error() string {
	return fmt.Sprintf("git exit status %d: %s", e.code, e.stderr)
}

func git(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	// These would point git away from dir.
	env := slices.DeleteFunc(os.Environ(), func(v string) bool {
		name, _, _ := strings.Cut(v, "=")
		return name == "GIT_DIR" || name == "GIT_WORK_TREE" || name == "GIT_COMMON_DIR"
	})
	// The error messages are matched above, so they must be in English.
	cmd.Env = append(env, "LC_ALL=C")
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return "", &gitError{exit.ExitCode(), strings.TrimSpace(stderr.String())}
	}
	if err != nil {
		return "", err
	}
	return strings.TrimSuffix(string(out), "\n"), nil
}

// cleanRemote removes credentials from a remote URL and makes equivalent
// spellings equal. Errors never repeat the URL, which may hold a secret.
func cleanRemote(remote, base string) (string, error) {
	if remote == "" {
		return "", nil
	}
	bad := errors.New("cannot read the origin URL safely; check remote.origin.url")
	if strings.Contains(remote, "::") && !strings.Contains(strings.SplitN(remote, "::", 2)[0], "/") {
		return "", bad // a remote helper address can hide credentials
	}
	if strings.Contains(remote, "://") {
		u, err := url.Parse(remote)
		if err != nil || u.Opaque != "" {
			return "", bad
		}
		// An ssh user name selects an account; elsewhere it is often a token.
		if u.User != nil && (u.Scheme == "ssh" || u.Scheme == "git+ssh") {
			u.User = url.User(u.User.Username())
		} else {
			u.User = nil
		}
		u.Host = strings.ToLower(u.Host)
		u.RawQuery, u.Fragment, u.RawFragment, u.ForceQuery = "", "", "", false
		u.Path, u.RawPath = trimRepo(u.Path), ""
		return u.String(), nil
	}
	// The scp form, [user@]host:path, has a colon before any slash.
	if host, path, ok := strings.Cut(remote, ":"); ok && !strings.Contains(host, "/") {
		return host + ":" + trimRepo(path), nil
	}
	if !filepath.IsAbs(remote) {
		remote = filepath.Join(base, remote)
	}
	return filepath.Clean(remote), nil
}

func trimRepo(path string) string {
	return strings.TrimSuffix(strings.TrimRight(path, "/"), ".git")
}
