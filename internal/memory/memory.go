// Package memory holds the core rules for saving and recalling memories.
package memory

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// Limits from docs/decisions/0003-budgeted-curated-memory.md, in characters.
const (
	MaxContentChars = 600
	MaxRecallChars  = 3000
)

// KindFact is the kind of a memory saved without one.
const KindFact = "fact"

// ScopeProject marks a memory visible only in its own project.
const ScopeProject = "project"

const (
	searchLimit = 50
	titleChars  = 80
)

var kinds = []string{"decision", KindFact, "preference", "gotcha"}

// Memory is one saved entry. Zero values mean "not known".
type Memory struct {
	ID           int64
	UID          string
	Scope        string
	ProjectID    int64
	Kind         string
	Content      string
	Agent        string
	Session      string
	Commit       string
	Files        []string
	CreatedAt    time.Time
	SupersededBy int64
}

// Store persists memories. Search returns the best matches first.
type Store interface {
	Add(ctx context.Context, m Memory) (int64, error)
	Search(ctx context.Context, projectID int64, query string, limit int) ([]Memory, error)
}

// Service applies the memory rules on top of a Store.
type Service struct {
	store Store
}

// NewService returns a Service that saves to store.
func NewService(store Store) *Service {
	return &Service{store: store}
}

var errNoProject = errors.New("no project given")

// Remember checks and saves a project memory, returning its id.
func (s *Service) Remember(ctx context.Context, m Memory) (int64, error) {
	if m.ProjectID <= 0 {
		return 0, errNoProject
	}
	m.Content = strings.TrimSpace(m.Content)
	if m.Content == "" {
		return 0, errors.New("memory is empty")
	}
	if !utf8.ValidString(m.Content) {
		return 0, errors.New("memory is not valid UTF-8")
	}
	if n := utf8.RuneCountInString(m.Content); n > MaxContentChars {
		return 0, fmt.Errorf("memory is %d characters; the limit is %d", n, MaxContentChars)
	}
	if m.Kind == "" {
		m.Kind = KindFact
	}
	if !slices.Contains(kinds, m.Kind) {
		return 0, fmt.Errorf("unknown kind %q; use one of %s", m.Kind, strings.Join(kinds, ", "))
	}
	m.ID, m.SupersededBy = 0, 0
	m.Scope = ScopeProject
	m.UID = rand.Text()
	m.CreatedAt = time.Now().UTC()

	id, err := s.store.Add(ctx, m)
	if err != nil {
		return 0, fmt.Errorf("remember: %w", err)
	}
	return id, nil
}

// Recall returns the project's memories matching query as plain text of at most
// MaxRecallChars characters: full entries first, then titles only. It returns
// an empty string when nothing matches.
func (s *Service) Recall(ctx context.Context, projectID int64, query string) (string, error) {
	if projectID <= 0 {
		return "", errNoProject
	}
	query = strings.TrimSpace(query)
	if query == "" {
		return "", errors.New("search text is empty")
	}
	found, err := s.store.Search(ctx, projectID, query, searchLimit)
	if err != nil {
		return "", fmt.Errorf("recall: %w", err)
	}

	var out strings.Builder
	used, full := 0, true
	for _, m := range found {
		// The project filter is enforced here, whatever the store returns.
		if m.ProjectID != projectID {
			continue
		}
		var entry string
		if full {
			entry = fullEntry(m)
			full = used+utf8.RuneCountInString(entry) <= MaxRecallChars
		}
		if !full {
			entry = titleEntry(m)
		}
		n := utf8.RuneCountInString(entry)
		if used+n > MaxRecallChars {
			break
		}
		used += n
		out.WriteString(entry)
	}
	return out.String(), nil
}

// fullEntry indents continuation lines so that saved text cannot pass itself
// off as another entry.
func fullEntry(m Memory) string {
	content := strings.ReplaceAll(m.Content, "\r", "")
	return fmt.Sprintf("#%d [%s] %s\n", m.ID, m.Kind, strings.ReplaceAll(content, "\n", "\n    "))
}

func titleEntry(m Memory) string {
	title := strings.Join(strings.Fields(m.Content), " ")
	if r := []rune(title); len(r) > titleChars {
		title = string(r[:titleChars-1]) + "…"
	}
	return fmt.Sprintf("#%d [%s] %s\n", m.ID, m.Kind, title)
}
