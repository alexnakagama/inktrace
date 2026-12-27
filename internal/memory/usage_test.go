package memory

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// capped returns n entries too long to all fit in a digest or a recall.
func capped(n int) []Memory {
	found := make([]Memory, n)
	for i := range found {
		found[i] = Memory{ID: int64(n - i), Scope: ScopeProject, ProjectID: 1, Kind: KindFact,
			Content: strings.Repeat("é", MaxContentChars)}
	}
	return found
}

func TestUsageLogged(t *testing.T) {
	ctx := context.Background()
	store := &fakeStore{found: capped(100)}
	s := NewService(store).WithUsageLog()

	digest, err := s.Digest(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	recall, err := s.Recall(ctx, 1, "x")
	if err != nil {
		t.Fatal(err)
	}
	byID, err := s.RecallID(ctx, 1, 100)
	if err != nil {
		t.Fatal(err)
	}
	// Every entry is one digest line, and at most 4 are whole in a recall.
	digestLines := strings.Count(digest, "\n") - 1
	fullEntries := strings.Count(recall, strings.Repeat("é", MaxContentChars))
	if digestLines <= 0 || digestLines >= 100 || fullEntries <= 0 {
		t.Fatalf("digest has %d lines and recall %d full entries", digestLines, fullEntries)
	}
	want := []Usage{
		{Path: UsageDigest, Chars: utf8.RuneCountInString(digest), Cut: 100 - digestLines},
		{Path: UsageRecall, Chars: utf8.RuneCountInString(recall), Cut: 100 - fullEntries},
		{Path: UsageRecallID, Chars: utf8.RuneCountInString(byID)},
	}
	if len(store.usage) != len(want) {
		t.Fatalf("logged %v, want %v", store.usage, want)
	}
	for i, got := range store.usage {
		if time.Since(got.At) > time.Minute {
			t.Errorf("row %d is at %v", i, got.At)
		}
		got.At = time.Time{}
		if got != want[i] {
			t.Errorf("row %d = %+v, want %+v", i, got, want[i])
		}
	}
	if got := store.usage[2].At.Sub(store.usageBefore); got != usageKept {
		t.Errorf("rows kept for %v, want %v", got, usageKept)
	}
	if store.usageWait <= 0 || store.usageWait > usageTimeout {
		t.Errorf("deadline in %v, want at most %v", store.usageWait, usageTimeout)
	}
}

func TestUsageOfEmptyResults(t *testing.T) {
	ctx := context.Background()
	store := &fakeStore{}
	s := NewService(store).WithUsageLog()
	if _, err := s.Digest(ctx, 1); err != nil {
		t.Fatal(err)
	}
	if len(store.usage) != 1 || store.usage[0].Path != UsageDigest || store.usage[0].Chars != 0 || store.usage[0].Cut != 0 {
		t.Errorf("empty digest logged %v", store.usage)
	}
	if _, err := s.Recall(ctx, 1, "x"); err != nil {
		t.Fatal(err)
	}
	if len(store.usage) != 2 || store.usage[1].Path != UsageRecall || store.usage[1].Chars != 0 || store.usage[1].Cut != 0 {
		t.Errorf("empty recall logged %v", store.usage)
	}
}

func TestUsageNotLogged(t *testing.T) {
	ctx := context.Background()
	store := &fakeStore{found: capped(3)}
	s := NewService(store)
	logged := s.WithUsageLog()

	// Off by default, and never for a search across projects.
	_, err1 := s.Digest(ctx, 1)
	_, err2 := s.Recall(ctx, 1, "x")
	_, err3 := s.RecallID(ctx, 1, 3)
	_, err4 := logged.RecallAll(ctx, "x")
	_, err5 := logged.RecallAllID(ctx, 3)
	if err := errors.Join(err1, err2, err3, err4, err5); err != nil {
		t.Fatal(err)
	}

	if _, err := logged.Recall(ctx, 1, " "); err == nil {
		t.Error("empty search text accepted")
	}
	if _, err := logged.RecallID(ctx, 1, 99); !errors.Is(err, ErrNotFound) {
		t.Errorf("RecallID = %v, want not found", err)
	}
	store.err = errors.New("broken")
	if _, err := logged.Digest(ctx, 1); err == nil {
		t.Error("Digest: no error")
	}
	if _, err := logged.Recall(ctx, 1, "x"); err == nil {
		t.Error("Recall: no error")
	}
	if len(store.usage) != 0 {
		t.Errorf("logged %v, want nothing", store.usage)
	}
}

func TestUsageFailureIsDropped(t *testing.T) {
	ctx := context.Background()
	store := &fakeStore{found: capped(3)}
	s := NewService(store)
	broken := &fakeStore{found: capped(3), usageErr: errors.New("locked")}
	logged := NewService(broken).WithUsageLog()

	for name, call := range map[string]func(*Service) (string, error){
		"digest":       func(s *Service) (string, error) { return s.Digest(ctx, 1) },
		"recall":       func(s *Service) (string, error) { return s.Recall(ctx, 1, "x") },
		"recall by id": func(s *Service) (string, error) { return s.RecallID(ctx, 1, 3) },
	} {
		want, err := call(s)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := call(logged); err != nil || got != want {
			t.Errorf("%s = %q, %v, want %q", name, got, err, want)
		}
	}
	if len(broken.usage) != 3 {
		t.Errorf("AddUsage called %d times, want 3", len(broken.usage))
	}
}

func TestUsageOfSaves(t *testing.T) {
	ctx := context.Background()
	m := Memory{ProjectID: 1, Content: "x"}
	for _, tc := range []struct {
		name       string
		same       int64
		supersedes int64
		want       string
	}{
		{"new", 0, 0, UsageSave},
		{"duplicate", 7, 0, UsageSaveDuplicate},
		{"duplicate that supersedes", 7, 3, UsageSaveDuplicate},
		{"superseding", 0, 3, UsageSaveSuperseding},
	} {
		store := &fakeStore{same: tc.same}
		if _, err := NewService(store).WithUsageLog().Remember(ctx, m, tc.supersedes); err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if len(store.usage) != 1 {
			t.Errorf("%s: logged %v, want one row", tc.name, store.usage)
			continue
		}
		got := store.usage[0]
		got.At = time.Time{}
		if want := (Usage{Path: tc.want}); got != want {
			t.Errorf("%s: logged %+v, want %+v", tc.name, got, want)
		}
	}

	failed := &fakeStore{err: errors.New("full")}
	if _, err := NewService(failed).WithUsageLog().Remember(ctx, m, 0); err == nil {
		t.Error("failed save: no error")
	}
	off := &fakeStore{}
	if _, err := NewService(off).Remember(ctx, m, 0); err != nil {
		t.Fatal(err)
	}
	if len(failed.usage) != 0 || len(off.usage) != 0 {
		t.Errorf("logged %v after a failed save and %v with logging off", failed.usage, off.usage)
	}

	broken := &fakeStore{usageErr: errors.New("locked")}
	saved, err := NewService(broken).WithUsageLog().Remember(ctx, m, 0)
	if err != nil || saved.ID != 1 || len(broken.usage) != 1 {
		t.Errorf("Remember = %+v, %v with %d AddUsage calls, want #1 and one call", saved, err, len(broken.usage))
	}
}

func TestUsageSummary(t *testing.T) {
	ctx := context.Background()
	var rows []Usage
	add := func(path string, cut int, sizes ...int) {
		for _, n := range sizes {
			rows = append(rows, Usage{Path: path, Chars: n, Cut: cut})
		}
	}
	// Rows of the paths are mixed and unsorted.
	add(UsageRecallID, 0, 50)
	add(UsageClosest, 0, 150)
	add(UsageRecall, 2, 3000)
	add(UsageDigest, 1, 2000)
	add(UsageRecall, 0, 0, 100, 0, 200)
	add(UsageDigest, 0, 900, 100, 800, 200, 700, 300, 600, 400, 500, 1000)
	add(UsageDigest, 0, 0, 0)
	add(UsageSaveSuperseding, 0, 0)
	add(UsageSave, 0, 0, 0, 0)
	add(UsageSaveDuplicate, 0, 0, 0)
	store := &fakeStore{usage: rows}

	got, err := NewService(store).Usage(ctx)
	want := "last 90 days, sizes in characters (about 4 per token)\n" +
		"digest: 13 times, median 600, p90 1000, max 2000 (cap 2000), entries cut in 1, without memories in 2\n" +
		"recall: 5 times, median 200, p90 3000, max 3000 (cap 3000), entries cut in 1, nothing found in 2\n" +
		"recall, closest matches: 1 times, median 150, p90 150, max 150 (cap 3000), entries cut in 0\n" +
		"recall by id: 1 times, median 50, p90 50, max 50 (cap 3000), entries cut in 0\n" +
		"saves by agents: 3 new, 2 duplicate, 1 superseding\n"
	if err != nil || got != want {
		t.Errorf("Usage = %q, %v, want %q", got, err, want)
	}
	if age := time.Since(store.usageSince); age < usageKept || age > usageKept+time.Minute {
		t.Errorf("Usage reads the last %v, want %v", age, usageKept)
	}
}

func TestUsageSummaryOfFewRows(t *testing.T) {
	ctx := context.Background()
	header := "last 90 days, sizes in characters (about 4 per token)\n"
	noSaves := "saves by agents: 0 new, 0 duplicate, 0 superseding\n"
	for _, tc := range []struct {
		rows []Usage
		want string
	}{
		{nil, ""},
		{[]Usage{{Path: UsageRecall}, {Path: UsageRecall}}, header + "recall: 2 times, nothing found in 2\n" + noSaves},
		{[]Usage{{Path: UsageDigest}, {Path: UsageDigest}}, header + "digest: 2 times, without memories in 2\n" + noSaves},
		{[]Usage{{Path: UsageSave}}, header + "saves by agents: 1 new, 0 duplicate, 0 superseding\n"},
		{[]Usage{{Path: "unknown"}}, ""},
	} {
		got, err := NewService(&fakeStore{usage: tc.rows}).Usage(ctx)
		if err != nil || got != tc.want {
			t.Errorf("Usage(%v) = %q, %v, want %q", tc.rows, got, err, tc.want)
		}
	}
	if _, err := NewService(&fakeStore{usageErr: errors.New("broken")}).Usage(ctx); err == nil {
		t.Error("Usage: no error")
	}
}
