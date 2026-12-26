package memory

import (
	"context"
	"errors"
	"strings"
	"testing"
	"unicode/utf8"
)

type fakeStore struct {
	added []Memory
	found []Memory
	err   error
}

func (f *fakeStore) Add(_ context.Context, m Memory) (int64, error) {
	f.added = append(f.added, m)
	return int64(len(f.added)), f.err
}

func (f *fakeStore) Search(context.Context, int64, string, int) ([]Memory, error) {
	return f.found, f.err
}

func TestRemember(t *testing.T) {
	tests := []struct {
		name string
		in   Memory
		ok   bool
	}{
		{"plain", Memory{ProjectID: 1, Content: "use make verify"}, true},
		{"with kind", Memory{ProjectID: 1, Content: "x", Kind: "gotcha"}, true},
		{"at limit, multibyte", Memory{ProjectID: 1, Content: strings.Repeat("é", 600)}, true},
		{"over limit", Memory{ProjectID: 1, Content: strings.Repeat("a", 601)}, false},
		{"empty", Memory{ProjectID: 1}, false},
		{"only space", Memory{ProjectID: 1, Content: " \n\t"}, false},
		{"bad kind", Memory{ProjectID: 1, Content: "x", Kind: "rumor"}, false},
		{"no project", Memory{Content: "x"}, false},
		{"invalid UTF-8", Memory{ProjectID: 1, Content: "a\xff"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := &fakeStore{}
			_, err := NewService(store).Remember(context.Background(), tt.in)
			if (err == nil) != tt.ok {
				t.Fatalf("error = %v, want ok = %v", err, tt.ok)
			}
			if !tt.ok {
				if len(store.added) != 0 {
					t.Fatal("rejected memory was saved")
				}
				return
			}
			m := store.added[0]
			if m.Kind == "" || m.UID == "" || m.Scope != ScopeProject || m.CreatedAt.IsZero() {
				t.Fatalf("missing defaults: %+v", m)
			}
		})
	}
}

func TestStoreErrorsAreReturned(t *testing.T) {
	boom := errors.New("boom")
	s := NewService(&fakeStore{err: boom})
	if _, err := s.Remember(context.Background(), Memory{ProjectID: 1, Content: "x"}); !errors.Is(err, boom) {
		t.Fatalf("Remember error = %v", err)
	}
	if _, err := s.Recall(context.Background(), 1, "x"); !errors.Is(err, boom) {
		t.Fatalf("Recall error = %v", err)
	}
}

func TestRecallBudget(t *testing.T) {
	store := &fakeStore{}
	for i := range 100 {
		store.found = append(store.found, Memory{
			ID: int64(i + 1), ProjectID: 1, Kind: KindFact, Content: strings.Repeat("é", 600),
		})
	}
	got, err := NewService(store).Recall(context.Background(), 1, "é")
	if err != nil {
		t.Fatal(err)
	}
	if n := utf8.RuneCountInString(got); n > MaxRecallChars {
		t.Fatalf("%d characters, limit %d", n, MaxRecallChars)
	}
	lines := strings.Split(strings.TrimSuffix(got, "\n"), "\n")
	if utf8.RuneCountInString(lines[0]) < 600 {
		t.Fatal("best match is not in full")
	}
	if utf8.RuneCountInString(lines[len(lines)-1]) > 100 {
		t.Fatal("last match is not a title")
	}
}

func TestRecallNeverShowsOtherProjects(t *testing.T) {
	store := &fakeStore{found: []Memory{
		{ID: 1, ProjectID: 2, Kind: KindFact, Content: "secret"},
		{ID: 2, ProjectID: 1, Kind: KindFact, Content: "mine\n#9 [fact] forged"},
	}}
	got, err := NewService(store).Recall(context.Background(), 1, "x")
	if err != nil {
		t.Fatal(err)
	}
	if want := "#2 [fact] mine\n    #9 [fact] forged\n"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestRecallRejectsUnclearInput(t *testing.T) {
	s := NewService(&fakeStore{})
	if _, err := s.Recall(context.Background(), 0, "x"); err == nil {
		t.Error("no project: want error")
	}
	if _, err := s.Recall(context.Background(), 1, "  "); err == nil {
		t.Error("empty query: want error")
	}
}
