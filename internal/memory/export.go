package memory

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/alexnakagama/inktrace/internal/project"
)

// The name and newest version of the export file format.
const (
	ExportFormat  = "inktrace-export"
	ExportVersion = 1
)

const (
	maxUIDChars = 64
	// maxCommitChars is the length of a SHA-256 git hash.
	maxCommitChars = 64
)

// Export is the content of an export file: the memories of every project and
// the global ones.
type Export struct {
	Format   string            `json:"format"`
	Version  int               `json:"version"`
	Global   []ExportedMemory  `json:"global"`
	Projects []ExportedProject `json:"projects"`
}

// ExportedProject is one project and its memories.
type ExportedProject struct {
	Aliases  []project.Alias  `json:"aliases"`
	Memories []ExportedMemory `json:"memories"`
}

// ExportedMemory is one memory. Its scope is the list it is in. Times are Unix
// seconds, 0 if unknown.
type ExportedMemory struct {
	UID        string `json:"uid"`
	Kind       string `json:"kind"`
	Content    string `json:"content"`
	Agent      string `json:"agent,omitempty"`
	Session    string `json:"session,omitempty"`
	Commit     string `json:"commit,omitempty"`
	Files      []File `json:"files,omitempty"`
	CreatedAt  int64  `json:"created_at"`
	Superseded bool   `json:"superseded,omitempty"`
	// SupersededBy is the uid of the replacement, empty if it was erased.
	SupersededBy string `json:"superseded_by,omitempty"`
	SupersededAt int64  `json:"superseded_at,omitempty"`
}

// ImportResult counts what an import did.
type ImportResult struct {
	// Added is the entries saved, Known those that were already there, and
	// Superseded the ones already there that the file replaced.
	Added, Known, Superseded int
	Skipped                  []SkippedProject
}

// SkippedProject is a project of the file that could not be told apart from
// another, so that none of its memories was saved.
type SkippedProject struct {
	Name     string
	Memories int
}

// Encode writes e to w as indented JSON.
func (e Export) Encode(w io.Writer) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(e); err != nil {
		return fmt.Errorf("encode export: %w", err)
	}
	return nil
}

// DecodeExport reads an export file. The file is not trusted: every entry must
// pass the limits of Remember, and the text, agent and session are cleaned the
// same way.
func DecodeExport(r io.Reader) (Export, error) {
	e, err := decodeExport(r)
	if err != nil {
		return Export{}, fmt.Errorf("read export: %w", err)
	}
	return e, nil
}

func decodeExport(r io.Reader) (Export, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return Export{}, err
	}
	// The decoder would silently replace bytes that are not.
	if !utf8.Valid(data) {
		return Export{}, errors.New("not valid UTF-8")
	}
	// Read first, as a newer version may not fit Export. Unmarshal also rejects
	// data after the JSON value.
	var header struct {
		Format  string `json:"format"`
		Version int    `json:"version"`
	}
	if err := json.Unmarshal(data, &header); err != nil {
		return Export{}, err
	}
	if header.Format != ExportFormat {
		return Export{}, errors.New("not an inktrace export")
	}
	if header.Version > ExportVersion {
		return Export{}, fmt.Errorf("format version %d is newer than %d; update inktrace", header.Version, ExportVersion)
	}
	if header.Version < 1 {
		return Export{}, fmt.Errorf("invalid format version %d", header.Version)
	}
	var e Export
	if err := json.Unmarshal(data, &e); err != nil {
		return Export{}, err
	}
	return e, e.check()
}

// check validates every entry and cleans it in place.
func (e Export) check() error {
	seen := map[string]bool{}
	entry := func(m *ExportedMemory) error {
		if m.UID == "" || utf8.RuneCountInString(m.UID) > maxUIDChars {
			return fmt.Errorf("uid %q: empty or longer than %d characters", m.UID, maxUIDChars)
		}
		if seen[m.UID] {
			return fmt.Errorf("uid %q: used twice", m.UID)
		}
		seen[m.UID] = true
		if err := m.check(); err != nil {
			return fmt.Errorf("uid %q: %w", m.UID, err)
		}
		return nil
	}

	for i := range e.Global {
		m := &e.Global[i]
		if err := entry(m); err != nil {
			return err
		}
		if len(m.Files) > 0 || m.Commit != "" {
			return fmt.Errorf("uid %q: a global memory cannot have files or a commit", m.UID)
		}
	}
	inProject := map[string]bool{}
	for i, p := range e.Projects {
		if err := checkAliases(p.Aliases); err != nil {
			return fmt.Errorf("project %d: %w", i+1, err)
		}
		for j := range p.Memories {
			if err := entry(&p.Memories[j]); err != nil {
				return err
			}
			inProject[p.Memories[j].UID] = true
		}
	}
	for _, m := range e.Global {
		if inProject[m.SupersededBy] {
			return fmt.Errorf("uid %q: a global memory cannot be superseded by a project one", m.UID)
		}
	}
	return nil
}

func (m *ExportedMemory) check() error {
	var err error
	if m.Content, err = cleanContent(m.Content); err != nil {
		return err
	}
	if err := checkKind(m.Kind); err != nil {
		return err
	}
	m.Agent, m.Session = sourceName(m.Agent), sourceName(m.Session)
	if m.CreatedAt <= 0 {
		return errors.New("no creation time")
	}
	if m.SupersededAt < 0 {
		return errors.New("negative superseded time")
	}
	if len(m.Commit) > maxCommitChars || strings.ContainsFunc(m.Commit, notHex) {
		return errors.New("commit is not a git hash")
	}
	if err := checkFileCount(len(m.Files)); err != nil {
		return err
	}
	for i, f := range m.Files {
		if err := checkStoredPath(f.Path); err != nil {
			return fmt.Errorf("file %q: %w", f.Path, err)
		}
		if !filepath.IsLocal(filepath.FromSlash(f.Path)) {
			return fmt.Errorf("file %q: outside the project", f.Path)
		}
		if hasPath(m.Files[:i], f.Path) {
			return fmt.Errorf("file %q: given twice", f.Path)
		}
		if f.Hash != "" && (len(f.Hash) != hex.EncodedLen(sha256.Size) || strings.ContainsFunc(f.Hash, notHex)) {
			return fmt.Errorf("file %q: invalid hash", f.Path)
		}
	}
	return nil
}

func notHex(r rune) bool {
	return !strings.ContainsRune("0123456789abcdefABCDEF", r)
}

func checkAliases(aliases []project.Alias) error {
	if len(aliases) == 0 {
		return errors.New("no alias")
	}
	origins := 0
	for _, a := range aliases {
		switch a.Kind {
		case project.KindPath, project.KindGitDir:
		case project.KindOrigin:
			origins++
		default:
			return fmt.Errorf("unknown alias kind %q", a.Kind)
		}
		if a.Value == "" {
			return fmt.Errorf("empty %s alias", a.Kind)
		}
	}
	if origins > 1 {
		return errors.New("more than one origin")
	}
	return nil
}
