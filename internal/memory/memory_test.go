package memory

import (
	"cmp"
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

type fakeStore struct {
	added []Memory
	found []Memory
	err   error

	// closest is what SearchAny and SearchAllAny return, and anyLimits the
	// limit of each call to them.
	closest   []Memory
	anyLimits []int

	deleted []int64

	same       int64
	similar    []Memory
	replaced   []int64
	superseded [][2]int64
	sameIn     []int64

	setFiles []fileUpdate
	// globalSame makes SetFiles act as for a global entry.
	globalSame bool

	purged   []purge
	purgeN   int
	purgeErr error

	usage       []Usage
	usageBefore time.Time
	usageWait   time.Duration // time left to AddUsage's deadline
	usageSince  time.Time
	usageErr    error

	projects []ProjectCount
}

func (f *fakeStore) Projects(context.Context) ([]ProjectCount, error) {
	return f.projects, f.err
}

func (f *fakeStore) AddUsage(ctx context.Context, u Usage, before time.Time) error {
	f.usage = append(f.usage, u)
	f.usageBefore = before
	if deadline, ok := ctx.Deadline(); ok {
		f.usageWait = time.Until(deadline)
	}
	return f.usageErr
}

func (f *fakeStore) UsageSince(_ context.Context, since time.Time) ([]Usage, error) {
	f.usageSince = since
	return f.usage, f.usageErr
}

type fileUpdate struct {
	project, id int64
	files       []File
}

type purge struct {
	before time.Time
	dryRun bool
}

func (f *fakeStore) Purge(_ context.Context, before time.Time, dryRun bool) (int, error) {
	f.purged = append(f.purged, purge{before, dryRun})
	return f.purgeN, cmp.Or(f.purgeErr, f.err)
}

func (f *fakeStore) Replace(_ context.Context, m Memory, oldID int64) (int64, error) {
	f.added = append(f.added, m)
	f.replaced = append(f.replaced, oldID)
	return int64(len(f.added)), f.err
}

func (f *fakeStore) Supersede(_ context.Context, _, oldID, newID int64) error {
	f.superseded = append(f.superseded, [2]int64{oldID, newID})
	return f.err
}

func (f *fakeStore) SetFiles(_ context.Context, projectID, id int64, files []File) (bool, error) {
	f.setFiles = append(f.setFiles, fileUpdate{projectID, id, files})
	return !f.globalSame, f.err
}

func (f *fakeStore) FindSame(_ context.Context, projectID int64, _, _ string) (int64, error) {
	f.sameIn = append(f.sameIn, projectID)
	return f.same, f.err
}

func (f *fakeStore) Similar(context.Context, int64, string, int) ([]Memory, error) {
	return f.similar, f.err
}

func (f *fakeStore) Export(context.Context) (Export, error) {
	return Export{}, f.err
}

func (f *fakeStore) Import(context.Context, Export, bool) (ImportResult, error) {
	return ImportResult{}, f.err
}

// Recent expects found to be newest first.
func (f *fakeStore) Recent(_ context.Context, _ int64, kinds []string, limit int) ([]Memory, error) {
	var out []Memory
	for _, m := range f.found {
		if (len(kinds) == 0 || slices.Contains(kinds, m.Kind)) && len(out) < limit {
			out = append(out, m)
		}
	}
	return out, f.err
}

func (f *fakeStore) Add(_ context.Context, m Memory) (int64, error) {
	f.added = append(f.added, m)
	return int64(len(f.added)), f.err
}

func (f *fakeStore) Search(context.Context, int64, string, int) ([]Memory, error) {
	return f.found, f.err
}

func (f *fakeStore) SearchAny(_ context.Context, _ int64, _ string, limit int) ([]Memory, error) {
	f.anyLimits = append(f.anyLimits, limit)
	return f.closest, f.err
}

func (f *fakeStore) SearchAllAny(_ context.Context, _ string, limit int) ([]Memory, error) {
	f.anyLimits = append(f.anyLimits, limit)
	return f.closest, f.err
}

// Get ignores the project, so that tests can check the core's own filter.
func (f *fakeStore) Get(_ context.Context, _, id int64) (Memory, error) {
	for _, m := range f.found {
		if m.ID == id {
			return m, f.err
		}
	}
	return Memory{}, cmp.Or(f.err, ErrNotFound)
}

func (f *fakeStore) SearchAll(context.Context, string, int) ([]Memory, error) {
	return f.found, f.err
}

func (f *fakeStore) GetAny(ctx context.Context, id int64) (Memory, error) {
	return f.Get(ctx, 0, id)
}

func (f *fakeStore) Delete(_ context.Context, _, id int64) error {
	f.deleted = append(f.deleted, id)
	return f.err
}

func TestForget(t *testing.T) {
	tests := []struct {
		name        string
		project, id int64
		storeErr    error
		ok, deletes bool
	}{
		{"found", 1, 7, nil, true, true},
		{"not found", 1, 7, ErrNotFound, false, true},
		{"zero id", 1, 0, nil, false, false},
		{"negative id", 1, -7, nil, false, false},
		{"no project", 0, 7, nil, false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := &fakeStore{err: tt.storeErr}
			err := NewService(store).Forget(context.Background(), tt.project, tt.id)
			if (err == nil) != tt.ok {
				t.Fatalf("error = %v, want ok = %v", err, tt.ok)
			}
			if tt.storeErr != nil && !errors.Is(err, tt.storeErr) {
				t.Errorf("error = %v, want %v", err, tt.storeErr)
			}
			if (len(store.deleted) == 1) != tt.deletes {
				t.Errorf("deleted = %v", store.deleted)
			}
		})
	}
}

func TestProjects(t *testing.T) {
	ctx := context.Background()
	long := "/" + strings.Repeat("a", 100)
	// Late on the 2nd west of UTC is the 3rd in UTC.
	latest := time.Date(2026, 1, 2, 23, 0, 0, 0, time.FixedZone("", -3*60*60))
	store := &fakeStore{projects: []ProjectCount{
		{Name: "/home/me/my api", Count: 12, Latest: latest},
		{Name: long, Count: 1, Latest: latest},
		{Name: "/a\nglobal: 9 memories", Count: 2, Latest: latest},
		{Name: "/b\x1b[2J", Count: 2, Latest: latest},
		{Name: "/c\x9b", Count: 2, Latest: latest},
		{Name: "", Count: 3, Latest: latest},
	}}
	got, err := NewService(store).WithUsageLog().Projects(ctx)
	want := "/home/me/my api: 12 memories, last saved 2026-01-03\n" +
		long + ": 1 memory, last saved 2026-01-03\n" +
		`"/a\nglobal: 9 memories": 2 memories, last saved 2026-01-03` + "\n" +
		`"/b\x1b[2J": 2 memories, last saved 2026-01-03` + "\n" +
		`"/c\x9b": 2 memories, last saved 2026-01-03` + "\n" +
		"global: 3 memories, last saved 2026-01-03\n"
	if err != nil || got != want {
		t.Errorf("Projects() = %q, %v, want %q", got, err, want)
	}
	if len(store.usage) != 0 {
		t.Errorf("logged usage %v", store.usage)
	}

	if got, err := NewService(&fakeStore{}).Projects(ctx); got != "" || err != nil {
		t.Errorf("no projects gave %q, %v", got, err)
	}
	boom := errors.New("boom")
	if _, err := NewService(&fakeStore{err: boom}).Projects(ctx); !errors.Is(err, boom) {
		t.Errorf("error = %v, want %v", err, boom)
	}
}

func TestConfirm(t *testing.T) {
	ctx := context.Background()
	root, stale := staleEntry(t, "port is 80")
	sub := filepath.Join(root, "sub")
	// The same name in the current folder must not be the one hashed.
	writeFile(t, filepath.Join(sub, "a.go"), "other")
	current, err := hashFiles(root, root, []string{"a.go", "b.go"})
	if err != nil {
		t.Fatal(err)
	}
	unmarked := Memory{ID: 3, ProjectID: 1, Files: current}
	theirs := Memory{ID: 4, ProjectID: 2, Files: stale.Files}
	gone := Memory{ID: 5, ProjectID: 1, Files: []File{stale.Files[0], {Path: "gone.go", Hash: "x"}}}
	found := []Memory{stale, unmarked, theirs, gone, globalEntry(6, "preference", "small diffs")}

	for _, m := range []Memory{stale, unmarked} {
		store := &fakeStore{found: found}
		if err := NewService(store).WithFiles(root, sub).Confirm(ctx, 1, m.ID); err != nil {
			t.Fatalf("#%d: %v", m.ID, err)
		}
		if u := store.setFiles; len(u) != 1 || u[0].project != 1 || u[0].id != m.ID || !slices.Equal(u[0].files, current) {
			t.Errorf("#%d: set files = %+v, want %+v", m.ID, u, current)
		}
	}

	tests := []struct {
		name        string
		project, id int64
		root, want  string
	}{
		{"deleted file", 1, 5, root, `confirm #5: file "gone.go": `},
		{"global", 1, 6, root, "confirm #6: it names no files, so it is never marked"},
		{"another project", 1, 4, root, "confirm #4: " + ErrNotFound.Error()},
		{"missing", 1, 9, root, "confirm #9: " + ErrNotFound.Error()},
		{"no root", 1, 2, "", "confirm #2: " + errNoRoot.Error()},
		{"zero id", 1, 0, root, "confirm: invalid id 0"},
		{"negative id", 1, -7, root, "confirm: invalid id -7"},
		{"no project", 0, 2, root, errNoProject.Error()},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := &fakeStore{found: found}
			err := NewService(store).WithFiles(tt.root, tt.root).Confirm(ctx, tt.project, tt.id)
			if err == nil || !strings.HasPrefix(err.Error(), tt.want) {
				t.Errorf("error = %v, want %q", err, tt.want)
			}
			if len(store.setFiles) != 0 {
				t.Errorf("set files = %+v", store.setFiles)
			}
		})
	}

	// The entry stopped being current between the read and the write.
	store := &fakeStore{found: found, globalSame: true}
	if err := NewService(store).WithFiles(root, root).Confirm(ctx, 1, 2); !errors.Is(err, ErrNotFound) {
		t.Errorf("nothing set: %v, want ErrNotFound", err)
	}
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
			_, err := NewService(store).Remember(context.Background(), tt.in, 0)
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

func TestRememberFiles(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "sub", "a.go"), "abc")
	in := Memory{ProjectID: 1, Content: "x", Files: []File{{Path: "a.go", Hash: "not this"}}}
	want := []File{{"sub/a.go", "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"}}
	service := func(store *fakeStore) *Service {
		return NewService(store).WithFiles(root, filepath.Join(root, "sub"))
	}

	store := &fakeStore{}
	saved, err := service(store).Remember(ctx, in, 0)
	if err != nil || saved.FilesUpdated || len(store.added) != 1 || !slices.Equal(store.added[0].Files, want) {
		t.Fatalf("new: saved = %+v, error = %v, added = %+v", saved, err, store.added)
	}

	store = &fakeStore{same: 7}
	saved, err = service(store).Remember(ctx, in, 0)
	if err != nil || !saved.FilesUpdated || len(store.setFiles) != 1 {
		t.Fatalf("again: saved = %+v, error = %v, updates = %v", saved, err, store.setFiles)
	}
	if u := store.setFiles[0]; u.project != 1 || u.id != 7 || !slices.Equal(u.files, want) {
		t.Errorf("again: update = %+v", u)
	}
	if got := saved.Report(0, ""); got != "already saved as #7, files updated" {
		t.Errorf("report = %q", got)
	}

	store = &fakeStore{same: 7, globalSame: true}
	if saved, err = service(store).Remember(ctx, in, 0); err != nil || saved.FilesUpdated {
		t.Errorf("same as a global entry: saved = %+v, error = %v", saved, err)
	}

	store = &fakeStore{same: 7}
	plain := Memory{ProjectID: 1, Content: "x"}
	if _, err := service(store).Remember(ctx, plain, 0); err != nil || len(store.setFiles) != 0 {
		t.Errorf("without files: error = %v, updates = %v", err, store.setFiles)
	}

	global, missing := in, in
	global.Scope = ScopeGlobal
	missing.Files = []File{{Path: "nope"}}
	store = &fakeStore{same: 7}
	for name, err := range map[string]error{
		"global":  second(service(store).Remember(ctx, global, 0)),
		"missing": second(service(store).Remember(ctx, missing, 0)),
		"no root": second(NewService(store).Remember(ctx, in, 0)),
		"bare":    second(NewService(store).WithFiles("", root).Remember(ctx, in, 0)),
	} {
		if err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if len(store.added) != 0 || len(store.setFiles) != 0 {
		t.Errorf("after errors: added = %v, updates = %v", store.added, store.setFiles)
	}
}

func second[T any](_ T, err error) error {
	return err
}

func TestRememberPurges(t *testing.T) {
	ctx := context.Background()
	in := Memory{ProjectID: 1, Content: "x"}
	for _, supersedes := range []int64{0, 3} {
		store := &fakeStore{}
		if _, err := NewService(store).Remember(ctx, in, supersedes); err != nil {
			t.Fatal(err)
		}
		want := purge{before: store.added[0].CreatedAt.Add(-180 * 24 * time.Hour)}
		if !slices.Equal(store.purged, []purge{want}) {
			t.Errorf("supersedes %d: purged %v, want %v", supersedes, store.purged, want)
		}
	}

	// Nothing is saved, so nothing is purged.
	store := &fakeStore{same: 7}
	if _, err := NewService(store).Remember(ctx, in, 0); err != nil || len(store.purged) != 0 {
		t.Errorf("duplicate: purged %v, %v", store.purged, err)
	}

	boom := errors.New("boom")
	store = &fakeStore{purgeErr: boom}
	if _, err := NewService(store).Remember(ctx, in, 0); !errors.Is(err, boom) || len(store.added) != 0 {
		t.Errorf("failed purge: added %v, %v", store.added, err)
	}
}

func TestPrune(t *testing.T) {
	ctx := context.Background()
	for _, dryRun := range []bool{false, true} {
		store := &fakeStore{purgeN: 2}
		n, err := NewService(store).Prune(ctx, dryRun)
		if n != 2 || err != nil || !slices.Equal(store.purged, []purge{{dryRun: dryRun}}) {
			t.Errorf("dry run %v: %d, %v, purged %v", dryRun, n, err, store.purged)
		}
	}
	boom := errors.New("boom")
	if _, err := NewService(&fakeStore{err: boom}).Prune(ctx, false); !errors.Is(err, boom) {
		t.Errorf("error = %v", err)
	}
}

func TestRememberDuplicate(t *testing.T) {
	for _, tt := range []struct {
		name       string
		supersedes int64
		superseded [][2]int64
	}{
		{"plain", 0, nil},
		{"supersedes another", 3, [][2]int64{{3, 7}}},
		{"supersedes itself", 7, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			store := &fakeStore{same: 7}
			got, err := NewService(store).Remember(context.Background(), Memory{ProjectID: 1, Content: "x"}, tt.supersedes)
			if err != nil {
				t.Fatal(err)
			}
			if got != (Saved{ID: 7, Duplicate: true}) || len(store.added) != 0 {
				t.Errorf("got %+v, added %v", got, store.added)
			}
			if !slices.Equal(store.superseded, tt.superseded) {
				t.Errorf("superseded = %v, want %v", store.superseded, tt.superseded)
			}
		})
	}
}

func TestRememberSupersedes(t *testing.T) {
	store := &fakeStore{similar: []Memory{{ID: 4, ProjectID: 1, Kind: KindFact, Content: "port is 80"}}}
	s := NewService(store)
	got, err := s.Remember(context.Background(), Memory{ProjectID: 1, Content: "port is 8080"}, 4)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(store.replaced, []int64{4}) || got.Similar != "" {
		t.Errorf("replaced = %v, got %+v", store.replaced, got)
	}
	if _, err := s.Remember(context.Background(), Memory{ProjectID: 1, Content: "x"}, -1); err == nil {
		t.Error("negative id: want error")
	}
}

func TestRememberListsSimilar(t *testing.T) {
	entry := func(id, project int64, content string) Memory {
		return Memory{ID: id, ProjectID: project, Kind: KindFact, Content: content}
	}
	store := &fakeStore{similar: []Memory{
		entry(1, 2, "deploy needs the token"),
		entry(2, 1, "deploy uses another thing entirely"),
		entry(3, 1, "Deploy needs a token."),
		entry(4, 1, "deploy needs the token now"),
		entry(5, 1, "the token"),
		entry(6, 1, "deploy needs the token"),
	}}
	got, err := NewService(store).Remember(context.Background(), Memory{ProjectID: 1, Content: "deploy needs the token"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	// Exactly half is enough for #5; only three are shown.
	want := "#3 [fact] Deploy needs a token.\n#4 [fact] deploy needs the token now\n#5 [fact] the token\n"
	if got.Similar != want {
		t.Errorf("similar = %q, want %q", got.Similar, want)
	}
}

func TestStoreErrorsAreReturned(t *testing.T) {
	boom := errors.New("boom")
	s := NewService(&fakeStore{err: boom})
	if _, err := s.Remember(context.Background(), Memory{ProjectID: 1, Content: "x"}, 0); !errors.Is(err, boom) {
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

func TestRecallFallsBackToClosest(t *testing.T) {
	ctx := context.Background()
	root, stale := staleEntry(t, "port\nis 80")
	theirs := Memory{ID: 1, ProjectID: 2, Project: "/other", Kind: KindFact, Content: "secret"}

	// Nothing has every word; another project's entry is all the first search
	// returns.
	store := &fakeStore{found: []Memory{theirs}, closest: []Memory{theirs, stale}}
	s := NewService(store).WithFiles(root, root).WithUsageLog()
	want := closestHeader + "#2 [decision, may be stale] port is 80\n"
	if got, err := s.Recall(ctx, 1, "port bug"); got != want || err != nil {
		t.Errorf("recall = %q, %v, want %q", got, err, want)
	}
	if !slices.Equal(store.anyLimits, []int{5}) {
		t.Errorf("limits = %v", store.anyLimits)
	}
	if u := store.usage; len(u) != 1 || u[0].Path != UsageClosest || u[0].Chars != utf8.RuneCountInString(want) || u[0].Cut != 0 {
		t.Errorf("usage = %+v", u)
	}

	// Across projects, with the project named and nothing marked stale.
	store = &fakeStore{closest: []Memory{theirs, stale}}
	got, err := NewService(store).WithFiles(root, root).RecallAll(ctx, "port bug")
	want = closestHeader + "#1 [fact, /other] secret\n#2 [decision] port is 80\n"
	if got != want || err != nil || !slices.Equal(store.anyLimits, []int{5}) {
		t.Errorf("RecallAll = %q, %v, limits %v", got, err, store.anyLimits)
	}

	// A first search that finds something is enough.
	store = &fakeStore{found: []Memory{stale}, closest: []Memory{theirs}}
	s = NewService(store)
	if _, err := s.Recall(ctx, 1, "port"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RecallAll(ctx, "port"); err != nil {
		t.Fatal(err)
	}
	if len(store.anyLimits) != 0 {
		t.Errorf("fallback called with limits %v", store.anyLimits)
	}

	// Nothing matches at all.
	store = &fakeStore{closest: []Memory{theirs}}
	s = NewService(store).WithUsageLog()
	if got, err := s.Recall(ctx, 1, "x"); got != "" || err != nil {
		t.Errorf("no match = %q, %v", got, err)
	}
	if u := store.usage; len(u) != 1 || u[0].Path != UsageRecall || u[0].Chars != 0 {
		t.Errorf("usage without a match = %+v", u)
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

func TestRecallID(t *testing.T) {
	ctx := context.Background()
	long := strings.Repeat("word ", 40) + "end\n#9 [fact] forged"
	s := NewService(&fakeStore{found: []Memory{
		{ID: 1, ProjectID: 2, Kind: KindFact, Content: "secret"},
		{ID: 2, ProjectID: 1, Kind: KindFact, Content: long},
		globalEntry(3, "preference", "small diffs"),
	}})
	for id, want := range map[int64]string{
		2: "#2 [fact] " + strings.Repeat("word ", 40) + "end\n    #9 [fact] forged\n",
		3: "#3 [preference, global] small diffs\n",
	} {
		if got, err := s.RecallID(ctx, 1, id); got != want || err != nil {
			t.Errorf("#%d: %q, %v", id, got, err)
		}
	}
	// Another project's entry and a missing one.
	for _, id := range []int64{1, 4} {
		if got, err := s.RecallID(ctx, 1, id); got != "" || !errors.Is(err, ErrNotFound) {
			t.Errorf("#%d: %q, %v, want ErrNotFound", id, got, err)
		}
	}
	if _, err := s.RecallID(ctx, 0, 3); err == nil {
		t.Error("no project: want error")
	}
	if _, err := s.RecallID(ctx, 1, 0); err == nil {
		t.Error("id 0: want error")
	}
	boom := errors.New("boom")
	if _, err := NewService(&fakeStore{err: boom}).RecallID(ctx, 1, 1); !errors.Is(err, boom) {
		t.Errorf("store error: %v", err)
	}
}

func TestProvenance(t *testing.T) {
	ctx := context.Background()
	commit := strings.Repeat("0123456789", 4)
	for want, m := range map[string]Memory{
		"    saved by: claude-code, session S, at commit 012345678901\n": {Agent: "claude-code", Session: "S", Commit: commit},
		"    saved by: claude-code\n":                                    {Agent: "claude-code"},
		"    saved: session S\n":                                         {Session: "S"},
		"    saved: at commit abc\n":                                     {Commit: "abc"},
		"":                                                               {},
	} {
		if got := provenanceLine(m); got != want {
			t.Errorf("provenanceLine(%+v) = %q, want %q", m, got, want)
		}
	}

	store := &fakeStore{}
	s := NewService(store)
	dirty := Memory{ProjectID: 1, Content: "a", Agent: " x\n#9 [fact]\tforged ", Session: strings.Repeat("é", 70), Commit: commit}
	if _, err := s.Remember(ctx, dirty, 0); err != nil {
		t.Fatal(err)
	}
	dirty.Scope, dirty.Content = ScopeGlobal, "b"
	if _, err := s.Remember(ctx, dirty, 0); err != nil {
		t.Fatal(err)
	}
	for i, wantCommit := range []string{commit, ""} {
		got := store.added[i]
		if got.Agent != "x #9 [fact] forged" || got.Session != strings.Repeat("é", 64) || got.Commit != wantCommit {
			t.Errorf("saved %q, %q, %q", got.Agent, got.Session, got.Commit)
		}
	}

	// The line counts against the budget, and only recall by id shows it.
	m := Memory{ID: 2, ProjectID: 1, Kind: KindFact, Content: "a" + strings.Repeat("\n", 598) + "b", Agent: "codex"}
	s = NewService(&fakeStore{found: []Memory{m}})
	got, err := s.RecallID(ctx, 1, 2)
	if err != nil || utf8.RuneCountInString(got) > MaxRecallChars || !strings.HasSuffix(got, "…\n    saved by: codex\n") {
		t.Errorf("recall by id: %d characters, %v", utf8.RuneCountInString(got), err)
	}
	for name, read := range map[string]func() (string, error){
		"recall": func() (string, error) { return s.Recall(ctx, 1, "a") },
		"digest": func() (string, error) { return s.Digest(ctx, 1) },
	} {
		if got, err := read(); err != nil || strings.Contains(got, "saved by") {
			t.Errorf("%s shows provenance: %v", name, err)
		}
	}
}

// staleEntry returns a root and an entry about two files in it, one of them
// changed since.
func staleEntry(t *testing.T, content string) (string, Memory) {
	t.Helper()
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "a.go"), "a")
	writeFile(t, filepath.Join(root, "b.go"), "b")
	files, err := hashFiles(root, root, []string{"a.go", "b.go"})
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, "a.go"), "edited")
	return root, Memory{ID: 2, ProjectID: 1, Kind: "decision", Content: content, Files: files}
}

func TestRecallMarksStale(t *testing.T) {
	ctx := context.Background()
	root, m := staleEntry(t, "port is 80")
	store := &fakeStore{found: []Memory{m}, similar: []Memory{m}}
	s := NewService(store).WithFiles(root, root)

	got, err := s.Recall(ctx, 1, "port")
	if want := "#2 [decision, may be stale] port is 80\n"; got != want || err != nil {
		t.Errorf("recall = %q, %v", got, err)
	}
	got, err = s.RecallID(ctx, 1, 2)
	if want := "#2 [decision, may be stale] port is 80\n    files: a.go (changed), b.go\n"; got != want || err != nil {
		t.Errorf("recall by id = %q, %v", got, err)
	}
	saved, err := s.Remember(ctx, Memory{ProjectID: 1, Content: "port is 80 now"}, 0)
	if want := "#2 [decision, may be stale] port is 80\n"; saved.Similar != want || err != nil {
		t.Errorf("similar = %q, %v", saved.Similar, err)
	}
	// Without a root there is nothing to compare with.
	got, err = NewService(store).RecallID(ctx, 1, 2)
	if want := "#2 [decision] port is 80\n    files: a.go, b.go\n"; got != want || err != nil {
		t.Errorf("without a root = %q, %v", got, err)
	}
}

func TestRecallIDWithFilesKeepsTheBudget(t *testing.T) {
	root, m := staleEntry(t, "a"+strings.Repeat("\n", 598)+"b")
	got, err := NewService(&fakeStore{found: []Memory{m}}).WithFiles(root, root).RecallID(context.Background(), 1, 2)
	if err != nil {
		t.Fatal(err)
	}
	if n := utf8.RuneCountInString(got); n > MaxRecallChars {
		t.Errorf("%d characters, limit %d", n, MaxRecallChars)
	}
	if !strings.HasSuffix(got, "…\n    files: a.go (changed), b.go\n") {
		t.Errorf("ends with %q", got[len(got)-60:])
	}
}

func TestDigestMarksStale(t *testing.T) {
	root, m := staleEntry(t, "port is 80")
	got, err := NewService(&fakeStore{found: []Memory{m}}).WithFiles(root, root).Digest(context.Background(), 1)
	if want := digestHeader + "#2 [decision, may be stale] port is 80\n"; got != want || err != nil {
		t.Errorf("digest = %q, %v", got, err)
	}
}

func TestSavedReport(t *testing.T) {
	tests := []struct {
		name       string
		saved      Saved
		supersedes int64
		want       string
	}{
		{"new", Saved{ID: 2}, 0, "saved #2"},
		{"duplicate", Saved{ID: 2, Duplicate: true}, 0, "already saved as #2"},
		{"superseding", Saved{ID: 2}, 1, "saved #2, superseding #1"},
		{"superseding itself", Saved{ID: 2, Duplicate: true}, 2, "already saved as #2"},
		{"similar", Saved{ID: 2, Similar: "#1 [fact] old\n"}, 0,
			"saved #2\nsimilar entries (to replace one, do this):\n#1 [fact] old"},
	}
	for _, tt := range tests {
		if got := tt.saved.Report(tt.supersedes, "do this"); got != tt.want {
			t.Errorf("%s: %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestDigest(t *testing.T) {
	ctx := context.Background()
	store := &fakeStore{found: []Memory{
		{ID: 4, ProjectID: 1, Kind: KindFact, Content: "new\nfact"},
		{ID: 3, ProjectID: 2, Kind: "decision", Content: "secret"},
		{ID: 2, ProjectID: 1, Kind: "gotcha", Content: "gotcha"},
		{ID: 1, ProjectID: 1, Kind: "decision", Content: "old decision"},
	}}
	got, err := NewService(store).Digest(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	want := digestHeader + "#1 [decision] old decision\n#4 [fact] new fact\n#2 [gotcha] gotcha\n"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestDigestBudget(t *testing.T) {
	store := &fakeStore{}
	// Newer gotchas must still appear after more old decisions than go first.
	store.found = append(store.found, Memory{ID: 1000, ProjectID: 1, Kind: "gotcha", Content: "new gotcha"})
	for i := range 100 {
		store.found = append(store.found, Memory{
			ID: int64(100 - i), ProjectID: 1, Kind: "decision", Content: strings.Repeat("é", 600),
		})
	}
	got, err := NewService(store).Digest(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if n := utf8.RuneCountInString(got); n > MaxDigestChars {
		t.Fatalf("%d characters, limit %d", n, MaxDigestChars)
	}
	if n := utf8.RuneCountInString(got); n <= MaxDigestChars-100 {
		t.Fatalf("only %d characters used", n)
	}
	// Twelve decisions fill less than the budget, so the gotcha follows them.
	lines := strings.Split(strings.TrimSuffix(got, "\n"), "\n")
	if len(lines) < digestFirst+2 || !strings.HasPrefix(lines[digestFirst+1], "#1000 ") {
		t.Fatalf("gotcha not after the first %d entries:\n%s", digestFirst, got)
	}
}

// digestTitles returns the entry lines of a digest and the titles in them.
func digestTitles(t *testing.T, found []Memory) (lines, titles []string) {
	t.Helper()
	got, err := NewService(&fakeStore{found: found}).Digest(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if n := utf8.RuneCountInString(got); n > MaxDigestChars {
		t.Fatalf("%d characters, limit %d", n, MaxDigestChars)
	}
	body, ok := strings.CutPrefix(got, digestHeader)
	if !ok {
		t.Fatalf("no header: %q", got)
	}
	lines = strings.Split(strings.TrimSuffix(body, "\n"), "\n")
	for _, line := range lines {
		_, title, _ := strings.Cut(line, "] ")
		titles = append(titles, title)
	}
	return lines, titles
}

func TestDigestTitleLength(t *testing.T) {
	entry := func(id int, content string) Memory {
		return Memory{ID: int64(id), ProjectID: 1, Kind: KindFact, Content: content}
	}
	long := strings.Repeat("é", MaxContentChars)

	t.Run("one long entry is whole", func(t *testing.T) {
		_, titles := digestTitles(t, []Memory{entry(1, "a\n\n"+strings.Repeat("é", 596)+"\tb")})
		if want := "a " + strings.Repeat("é", 596) + " b"; len(titles) != 1 || titles[0] != want {
			t.Errorf("titles = %q", titles)
		}
	})

	t.Run("long entries share the room", func(t *testing.T) {
		var found []Memory
		for i := range 12 {
			found = append(found, entry(12-i, long))
		}
		lines, titles := digestTitles(t, found)
		if len(titles) != 12 {
			t.Fatalf("%d entries", len(titles))
		}
		n := utf8.RuneCountInString(titles[0])
		for _, title := range titles {
			if utf8.RuneCountInString(title) != n || !strings.HasSuffix(title, "…") {
				t.Fatalf("unequal or whole titles: %q", titles)
			}
		}
		used := utf8.RuneCountInString(digestHeader + strings.Join(lines, "\n") + "\n")
		if n <= titleChars || used <= MaxDigestChars-12 {
			t.Errorf("titles of %d, %d characters used", n, used)
		}
	})

	t.Run("short entry leaves its room", func(t *testing.T) {
		found := []Memory{entry(3, "short"), entry(2, long), entry(1, long)}
		_, titles := digestTitles(t, found)
		if len(titles) != 3 || titles[0] != "short" || titles[1] != long || titles[2] != long {
			t.Errorf("titles = %q", titles)
		}
		for i := range 4 {
			found = append(found, entry(10+i, long))
		}
		_, shared := digestTitles(t, found)
		_, without := digestTitles(t, found[1:])
		if len(shared) != 7 || utf8.RuneCountInString(shared[1]) >= utf8.RuneCountInString(without[0]) ||
			utf8.RuneCountInString(shared[1]) <= (MaxDigestChars-utf8.RuneCountInString(digestHeader))/7-len("#13 [fact] \n") {
			t.Errorf("titles = %q", shared)
		}
	})

	t.Run("same entries as with short titles", func(t *testing.T) {
		var found []Memory
		want := digestHeader
		for i := range 100 {
			found = append(found, entry(100-i, long))
		}
		for _, m := range found {
			next := titleEntry(m, false)
			if utf8.RuneCountInString(want+next) > MaxDigestChars {
				break
			}
			want += next
		}
		lines, _ := digestTitles(t, found)
		wantLines := strings.Split(strings.TrimSuffix(strings.TrimPrefix(want, digestHeader), "\n"), "\n")
		if len(lines) != len(wantLines) {
			t.Fatalf("%d entries, want %d", len(lines), len(wantLines))
		}
		for i, line := range lines {
			id, _, _ := strings.Cut(line, " ")
			if !strings.HasPrefix(wantLines[i], id+" ") {
				t.Errorf("line %d is %s, want %q", i, id, wantLines[i])
			}
		}
	})
}

func TestDigestCountsLabels(t *testing.T) {
	root, m := staleEntry(t, strings.Repeat("é", MaxContentChars))
	found := []Memory{m, globalEntry(3, "preference", strings.Repeat("é", MaxContentChars))}
	for i := range 6 {
		found = append(found, Memory{ID: int64(10 + i), ProjectID: 1, Kind: KindFact, Content: strings.Repeat("é", 600)})
	}
	got, err := NewService(&fakeStore{found: found}).WithFiles(root, root).Digest(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if n := utf8.RuneCountInString(got); n > MaxDigestChars || n <= MaxDigestChars-len(found) {
		t.Errorf("%d characters, limit %d", n, MaxDigestChars)
	}
	if !strings.Contains(got, ", may be stale] é") || !strings.Contains(got, ", global] é") {
		t.Errorf("labels missing:\n%s", got)
	}
}

func TestDigestEmptyAndErrors(t *testing.T) {
	ctx := context.Background()
	if got, err := NewService(&fakeStore{}).Digest(ctx, 1); got != digestIntro+"\n" || err != nil {
		t.Errorf("no memories: got %q, %v", got, err)
	}
	if _, err := NewService(&fakeStore{}).Digest(ctx, -1); err == nil {
		t.Error("negative project: want error")
	}
	boom := errors.New("boom")
	if _, err := NewService(&fakeStore{err: boom}).Digest(ctx, 1); !errors.Is(err, boom) {
		t.Errorf("error = %v", err)
	}
}

func TestList(t *testing.T) {
	ctx := context.Background()
	long := strings.Repeat("é", MaxContentChars)
	store := &fakeStore{found: []Memory{
		globalEntry(100, "preference", "small\ndiffs"),
		{ID: 99, ProjectID: 2, Kind: KindFact, Content: "secret"},
	}}
	// More titles than fit in a digest.
	for i := range 40 {
		store.found = append(store.found, Memory{ID: int64(40 - i), ProjectID: 1, Kind: "decision", Content: long})
	}
	s := NewService(store)

	got, err := s.List(ctx, 1, "", false)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(got, "\n"), "\n")
	if len(lines) != 41 || lines[0] != "#100 [preference, global] small diffs" ||
		!strings.HasPrefix(lines[40], "#1 [decision] ") {
		t.Errorf("%d lines:\n%s", len(lines), got)
	}
	if n := utf8.RuneCountInString(got); n <= MaxDigestChars {
		t.Errorf("only %d characters", n)
	}
	if strings.Contains(got, "secret") {
		t.Error("shows another project's entry")
	}

	got, err = s.List(ctx, 1, "preference", false)
	if want := "#100 [preference, global] small diffs\n"; got != want || err != nil {
		t.Errorf("by kind: %q, %v", got, err)
	}
	got, err = s.List(ctx, 0, "", false)
	if want := "#100 [preference, global] small diffs\n"; got != want || err != nil {
		t.Errorf("without a project: %q, %v", got, err)
	}
	if len(store.usage) != 0 {
		t.Errorf("logged usage: %+v", store.usage)
	}
}

func TestListMarksStale(t *testing.T) {
	root, m := staleEntry(t, "port is 80")
	got, err := NewService(&fakeStore{found: []Memory{m}}).WithFiles(root, root).List(context.Background(), 1, "", false)
	if want := "#2 [decision, may be stale] port is 80\n"; got != want || err != nil {
		t.Errorf("list = %q, %v", got, err)
	}
}

func TestListOnlyStale(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "a.go"), "a")
	writeFile(t, filepath.Join(root, "b.go"), "b")
	files, err := hashFiles(root, root, []string{"a.go", "b.go"})
	if err != nil {
		t.Fatal(err)
	}
	a, b := files[0], files[1]
	writeFile(t, filepath.Join(root, "a.go"), "edited")
	store := &fakeStore{found: []Memory{
		{ID: 5, ProjectID: 2, Kind: "decision", Content: "secret", Files: []File{a}},
		{ID: 4, ProjectID: 1, Kind: KindFact, Content: "no files"},
		{ID: 3, ProjectID: 1, Kind: KindFact, Content: "unchanged", Files: []File{b}},
		{ID: 2, ProjectID: 1, Kind: "decision", Content: "port is 80", Files: []File{a, b}},
		{ID: 1, ProjectID: 1, Kind: KindFact, Content: "host is local", Files: []File{a}},
	}}
	s := NewService(store).WithFiles(root, root)

	first := "#2 [decision, may be stale] port is 80\n    files: a.go (changed), b.go\n"
	second := "#1 [fact, may be stale] host is local\n    files: a.go (changed)\n"
	got, err := s.List(ctx, 1, "", true)
	if want := first + second; got != want || err != nil {
		t.Errorf("stale = %q, %v", got, err)
	}
	got, err = s.List(ctx, 1, "decision", true)
	if got != first || err != nil {
		t.Errorf("by kind = %q, %v", got, err)
	}
	got, err = NewService(store).List(ctx, 1, "", true)
	if got != "" || err != nil {
		t.Errorf("without a root = %q, %v", got, err)
	}
}

func TestListEmptyAndErrors(t *testing.T) {
	ctx := context.Background()
	if got, err := NewService(&fakeStore{}).List(ctx, 1, "", false); got != "" || err != nil {
		t.Errorf("no memories: got %q, %v", got, err)
	}
	if _, err := NewService(&fakeStore{}).List(ctx, -1, "", false); err == nil {
		t.Error("negative project: want error")
	}
	if _, err := NewService(&fakeStore{}).List(ctx, 1, "todo", false); err == nil || !strings.Contains(err.Error(), "unknown kind") {
		t.Errorf("unknown kind: %v", err)
	}
	boom := errors.New("boom")
	if _, err := NewService(&fakeStore{err: boom}).List(ctx, 1, "", false); !errors.Is(err, boom) {
		t.Errorf("error = %v", err)
	}
}

func globalEntry(id int64, kind, content string) Memory {
	return Memory{ID: id, Scope: ScopeGlobal, Kind: kind, Content: content}
}

func TestRememberScope(t *testing.T) {
	for _, tt := range []struct {
		scope, want string
		sameIn      int64
	}{
		{"", ScopeProject, 1},
		{ScopeProject, ScopeProject, 1},
		{ScopeGlobal, ScopeGlobal, 0},
	} {
		store := &fakeStore{}
		_, err := NewService(store).Remember(context.Background(), Memory{ProjectID: 1, Scope: tt.scope, Content: "x"}, 0)
		if err != nil {
			t.Fatal(err)
		}
		if m := store.added[0]; m.Scope != tt.want || m.ProjectID != 1 {
			t.Errorf("scope %q: saved %+v", tt.scope, m)
		}
		if !slices.Equal(store.sameIn, []int64{tt.sameIn}) {
			t.Errorf("scope %q: looked for duplicates in %v", tt.scope, store.sameIn)
		}
	}

	s := NewService(&fakeStore{})
	for name, m := range map[string]Memory{
		"unknown scope":     {ProjectID: 1, Scope: "team", Content: "x"},
		"global no project": {Scope: ScopeGlobal, Content: "x"},
	} {
		if _, err := s.Remember(context.Background(), m, 0); err == nil {
			t.Errorf("%s: want error", name)
		}
	}
}

func TestSupersedeErrorExplainsGlobalRule(t *testing.T) {
	for scope, explains := range map[string]bool{ScopeProject: true, ScopeGlobal: false} {
		s := NewService(&supersedeFails{})
		_, err := s.Remember(context.Background(), Memory{ProjectID: 1, Scope: scope, Content: "x"}, 3)
		if !errors.Is(err, ErrNotFound) || strings.Contains(err.Error(), "global one") != explains {
			t.Errorf("%s: %v", scope, err)
		}
	}
}

// supersedeFails finds nothing to supersede.
type supersedeFails struct{ fakeStore }

func (*supersedeFails) Replace(context.Context, Memory, int64) (int64, error) {
	return 0, ErrNotFound
}

func TestGlobalEntriesAreShownAndLabelled(t *testing.T) {
	ctx := context.Background()
	store := &fakeStore{found: []Memory{
		globalEntry(3, "preference", "small diffs"),
		{ID: 2, Scope: ScopeProject, ProjectID: 2, Kind: KindFact, Content: "secret"},
		{ID: 1, Scope: ScopeProject, ProjectID: 1, Kind: KindFact, Content: "mine"},
	}}
	store.similar = store.found
	s := NewService(store)

	got, err := s.Recall(ctx, 1, "x")
	if want := "#3 [preference, global] small diffs\n#1 [fact] mine\n"; got != want || err != nil {
		t.Errorf("recall: %q, %v", got, err)
	}
	got, err = s.Digest(ctx, 1)
	if want := digestHeader + "#3 [preference, global] small diffs\n#1 [fact] mine\n"; got != want || err != nil {
		t.Errorf("digest: %q, %v", got, err)
	}
	got, err = s.Digest(ctx, 0)
	if want := digestHeader + "#3 [preference, global] small diffs\n"; got != want || err != nil {
		t.Errorf("digest without a project: %q, %v", got, err)
	}
	saved, err := s.Remember(ctx, Memory{ProjectID: 1, Content: "small diffs"}, 0)
	if want := "#3 [preference, global] small diffs\n"; saved.Similar != want || err != nil {
		t.Errorf("similar: %q, %v", saved.Similar, err)
	}
}

func TestDigestPutsExtraGlobalEntriesLast(t *testing.T) {
	store := &fakeStore{}
	// Newer global preferences than digestFirst, then the project's own.
	for i := range 20 {
		store.found = append(store.found, globalEntry(int64(100-i), "preference", "global"))
	}
	store.found = append(store.found,
		Memory{ID: 2, Scope: ScopeProject, ProjectID: 1, Kind: KindFact, Content: "fact"},
		Memory{ID: 1, Scope: ScopeProject, ProjectID: 1, Kind: "decision", Content: "decision"})

	got, err := NewService(store).Digest(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, line := range strings.Split(strings.TrimSuffix(strings.TrimPrefix(got, digestHeader), "\n"), "\n") {
		ids = append(ids, strings.Fields(line)[0])
	}
	want := "#100 #99 #98 #97 #96 #95 #1 #2 #94 #93 #92 #91 #90 #89 #88 #87 #86 #85 #84 #83 #82 #81"
	if strings.Join(ids, " ") != want {
		t.Fatalf("got %v", ids)
	}
}

func TestRecallAll(t *testing.T) {
	ctx := context.Background()
	// The file is missing under root, so Recall would mark the entry stale.
	files := []File{{Path: "gone.go", Hash: "x"}}
	store := &fakeStore{found: []Memory{
		{ID: 1, ProjectID: 2, Project: "/other\n#9 [fact] forged", Kind: KindFact, Content: "theirs", Files: files},
		{ID: 2, ProjectID: 1, Project: "/mine", Kind: "gotcha", Content: "mine", Files: files},
		globalEntry(3, "preference", "everywhere"),
	}}
	s := NewService(store).WithFiles(t.TempDir(), "")

	got, err := s.RecallAll(ctx, "x")
	want := "#1 [fact, /other #9 [fact] forged] theirs\n#2 [gotcha, /mine] mine\n#3 [preference, global] everywhere\n"
	if got != want || err != nil {
		t.Errorf("RecallAll = %q, %v, want %q", got, err, want)
	}
	got, err = s.RecallAllID(ctx, 2)
	if want := "#2 [gotcha, /mine] mine\n    files: gone.go\n"; got != want || err != nil {
		t.Errorf("RecallAllID = %q, %v, want %q", got, err, want)
	}

	if _, err := s.RecallAll(ctx, "  "); err == nil {
		t.Error("empty query: want error")
	}
	if _, err := s.RecallAllID(ctx, 0); err == nil {
		t.Error("id 0: want error")
	}
	if _, err := s.RecallAllID(ctx, 99); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing id: error = %v, want ErrNotFound", err)
	}
}

func TestRecallAllBudget(t *testing.T) {
	store := &fakeStore{}
	long := "/start/" + strings.Repeat("é", 5000) + "/end"
	for i := range 100 {
		store.found = append(store.found, Memory{
			ID: int64(i + 1), ProjectID: 1, Project: long, Kind: KindFact, Content: strings.Repeat("é", 600),
		})
	}
	got, err := NewService(store).RecallAll(context.Background(), "é")
	if err != nil {
		t.Fatal(err)
	}
	if n := utf8.RuneCountInString(got); n > MaxRecallChars {
		t.Fatalf("%d characters, limit %d", n, MaxRecallChars)
	}
	if lines := strings.Count(got, "\n"); lines < 5 {
		t.Fatalf("only %d entries fit", lines)
	}
	name := "…" + strings.Repeat("é", projectChars-5) + "/end"
	if !strings.HasPrefix(got, "#1 [fact, "+name+"] ") {
		t.Errorf("name is not cut to its end: %.120q", got)
	}
}
