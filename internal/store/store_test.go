package store

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/alexnakagama/inktrace/internal/memory"
	"github.com/alexnakagama/inktrace/internal/project"
)

func openTest(t *testing.T, path string) *DB {
	t.Helper()
	db, err := Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func addProject(t *testing.T, db *DB) int64 {
	t.Helper()
	res, err := db.db.Exec(`INSERT INTO projects DEFAULT VALUES`)
	if err != nil {
		t.Fatal(err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func remember(t *testing.T, db *DB, project int64, content string) int64 {
	t.Helper()
	saved, err := memory.NewService(db).Remember(context.Background(), memory.Memory{ProjectID: project, Content: content}, 0)
	if err != nil {
		t.Fatal(err)
	}
	return saved.ID
}

func search(t *testing.T, db *DB, project int64, query string) []memory.Memory {
	t.Helper()
	found, err := db.Search(context.Background(), project, query, 10)
	if err != nil {
		t.Fatalf("search %q: %v", query, err)
	}
	return found
}

func TestAddAndSearch(t *testing.T) {
	// The name has characters that are special in a database URI.
	path := filepath.Join(t.TempDir(), "new dir", "a?b#c%20.db")
	db := openTest(t, path)
	mine, other := addProject(t, db), addProject(t, db)

	_, err := db.Add(context.Background(), memory.Memory{
		UID: "u1", Scope: memory.ScopeProject, ProjectID: mine, Kind: memory.KindFact,
		Content: "deploy needs the staging token", Agent: "a", Session: "s", Commit: "c",
		Files: []memory.File{{Path: "x.go", Hash: "h1"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	remember(t, db, other, "deploy secret of another project")

	found := search(t, db, mine, "DEPLOY token")
	if len(found) != 1 {
		t.Fatalf("found %d, want 1", len(found))
	}
	m := found[0]
	if m.ProjectID != mine || m.Agent != "a" || m.Commit != "c" || len(m.Files) != 1 || m.Files[0] != (memory.File{Path: "x.go", Hash: "h1"}) {
		t.Fatalf("got %+v", m)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v", info.Mode().Perm())
	}

	db.Close()
	if got := search(t, openTest(t, path), mine, "staging"); len(got) != 1 {
		t.Fatalf("after reopening: found %d", len(got))
	}
}

func TestSearchMatchesWordForms(t *testing.T) {
	db := openTest(t, filepath.Join(t.TempDir(), "t.db"))
	p := addProject(t, db)
	remember(t, db, p, "Tests fail without a timezone")

	if got := search(t, db, p, "failing test"); len(got) != 1 {
		t.Fatalf("found %d, want 1", len(got))
	}
}

func TestSearchAny(t *testing.T) {
	ctx := context.Background()
	db := openTest(t, filepath.Join(t.TempDir(), "t.db"))
	mine, other := addProject(t, db), addProject(t, db)
	one := remember(t, db, mine, "the timezone is UTC")
	two := remember(t, db, mine, "a timezone test fails")
	theirs := remember(t, db, other, "timezone test of another project")
	old := remember(t, db, mine, "timezone test outdated")
	if _, err := db.Replace(ctx, newMemory(mine, "next", "replacement"), old); err != nil {
		t.Fatal(err)
	}
	ids := func(found []memory.Memory, err error) []int64 {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		var got []int64
		for _, m := range found {
			got = append(got, m.ID)
		}
		return got
	}

	// One-character words are ignored.
	const query = "timezone test a bug"
	if got := ids(db.SearchAny(ctx, mine, query, 10)); !slices.Equal(got, []int64{two, one}) {
		t.Errorf("SearchAny = %v, want %v", got, []int64{two, one})
	}
	all := ids(db.SearchAllAny(ctx, query, 10))
	slices.Sort(all)
	if want := []int64{one, two, theirs}; !slices.Equal(all, want) {
		t.Errorf("SearchAllAny = %v, want %v", all, want)
	}
	if got := ids(db.SearchAny(ctx, mine, "a ?!", 10)); len(got) != 0 {
		t.Errorf("no usable word: got %v", got)
	}
}

func TestSearchTreatsSyntaxAsText(t *testing.T) {
	db := openTest(t, filepath.Join(t.TempDir(), "t.db"))
	p := addProject(t, db)
	remember(t, db, p, `run "make verify" AND NOT the old-script (v2) content:x`)

	for _, q := range []string{`"make`, "AND", "NOT", "old-script", "(v2)", "content:x", "verify - *", "a\x00b", `"`, "*", "NEAR("} {
		search(t, db, p, q)
	}
	if len(search(t, db, p, "old-script (v2) -")) != 1 {
		t.Error("punctuated words did not match")
	}
	if len(search(t, db, p, "-- *")) != 0 {
		t.Error("punctuation alone matched")
	}
}

func TestSearchSkipsSupersededAndDeleted(t *testing.T) {
	db := openTest(t, filepath.Join(t.TempDir(), "t.db"))
	p := addProject(t, db)
	old := remember(t, db, p, "port is 80")
	current := remember(t, db, p, "port is 8080")

	if _, err := db.db.Exec(`UPDATE memories SET superseded_by = ? WHERE id = ?`, current, old); err != nil {
		t.Fatal(err)
	}
	if got := search(t, db, p, "port"); len(got) != 1 || got[0].ID != current {
		t.Fatalf("got %+v", got)
	}
	if _, err := db.db.Exec(`DELETE FROM memories WHERE id = ?`, current); err != nil {
		t.Fatal(err)
	}
	if got := search(t, db, p, "port"); len(got) != 0 {
		t.Fatalf("got %+v", got)
	}
}

func newMemory(project int64, uid, content string) memory.Memory {
	return memory.Memory{
		UID: uid, Scope: memory.ScopeProject, ProjectID: project, Kind: memory.KindFact, Content: content,
	}
}

func count(t *testing.T, db *DB) int {
	t.Helper()
	var n int
	if err := db.db.QueryRow(`SELECT count(*) FROM memories`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestReplace(t *testing.T) {
	ctx := context.Background()
	db := openTest(t, filepath.Join(t.TempDir(), "t.db"))
	mine, other := addProject(t, db), addProject(t, db)
	old := remember(t, db, mine, "port is 80")
	theirs := remember(t, db, other, "port is 22")

	id, err := db.Replace(ctx, newMemory(mine, "u1", "port is 8080"), old)
	if err != nil {
		t.Fatal(err)
	}
	if got := search(t, db, mine, "port"); len(got) != 1 || got[0].ID != id {
		t.Fatalf("got %+v", got)
	}

	// Already superseded, another project's, missing, and the id that the
	// insert itself is about to take.
	before := count(t, db)
	for _, target := range []int64{old, theirs, id + 100, id + 1} {
		if _, err := db.Replace(ctx, newMemory(mine, "u2", "port is 9090"), target); !errors.Is(err, memory.ErrNotFound) {
			t.Errorf("replace #%d: %v, want ErrNotFound", target, err)
		}
	}
	if n := count(t, db); n != before {
		t.Errorf("%d memories after failed replaces, want %d", n, before)
	}
	if len(search(t, db, other, "port")) != 1 {
		t.Error("another project's memory was superseded")
	}
}

func TestSupersede(t *testing.T) {
	ctx := context.Background()
	db := openTest(t, filepath.Join(t.TempDir(), "t.db"))
	mine, other := addProject(t, db), addProject(t, db)
	old := remember(t, db, mine, "port is 80")
	current := remember(t, db, mine, "port is 8080")
	theirs := remember(t, db, other, "port is 22")

	for _, target := range []int64{theirs, current + 100, current} {
		if err := db.Supersede(ctx, mine, target, current); !errors.Is(err, memory.ErrNotFound) {
			t.Errorf("supersede #%d: %v, want ErrNotFound", target, err)
		}
	}
	before := time.Now().Unix()
	if err := db.Supersede(ctx, mine, old, current); err != nil {
		t.Fatal(err)
	}
	if at := supersededAt(t, db, old); at < before || at > time.Now().Unix() {
		t.Errorf("superseded at %d, want now", at)
	}
	if got := search(t, db, mine, "port"); len(got) != 1 || got[0].ID != current {
		t.Fatalf("got %+v", got)
	}
	if err := db.Supersede(ctx, mine, old, current); !errors.Is(err, memory.ErrNotFound) {
		t.Errorf("supersede twice: %v, want ErrNotFound", err)
	}
}

// oldMemories is the table as it was before superseded_at.
const oldMemories = `CREATE TABLE memories (
	id            INTEGER PRIMARY KEY AUTOINCREMENT,
	uid           TEXT NOT NULL UNIQUE,
	scope         TEXT NOT NULL CHECK (scope IN ('global', 'project')),
	project_id    INTEGER REFERENCES projects (id),
	kind          TEXT NOT NULL CHECK (kind IN ('decision', 'fact', 'preference', 'gotcha')),
	content       TEXT NOT NULL,
	agent         TEXT NOT NULL DEFAULT '',
	session       TEXT NOT NULL DEFAULT '',
	"commit"      TEXT NOT NULL DEFAULT '',
	files         TEXT NOT NULL DEFAULT '[]',
	created_at    INTEGER NOT NULL,
	superseded_by INTEGER,
	CHECK ((scope = 'project') = (project_id IS NOT NULL))
)`

// unstemIndex gives the database the search index it had before stemming.
func unstemIndex(t *testing.T, db *DB) {
	t.Helper()
	for _, statement := range []string{
		`DROP TABLE memories_fts`,
		`CREATE VIRTUAL TABLE IF NOT EXISTS memories_fts USING fts5 (
			content, content = 'memories', content_rowid = 'id'
		)`,
		`INSERT INTO memories_fts (memories_fts) VALUES ('rebuild')`,
	} {
		if _, err := db.db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
}

func TestStemIndexUpgrades(t *testing.T) {
	path := filepath.Join(t.TempDir(), "t.db")
	db := openTest(t, path)
	p := addProject(t, db)
	unstemIndex(t, db)
	remember(t, db, p, "Tests fail without a timezone")
	if got := search(t, db, p, "failing test"); len(got) != 0 {
		t.Fatalf("old index matched word forms: %+v", got)
	}
	db.Close()

	db = openTest(t, path)
	if got := search(t, db, p, "failing test"); len(got) != 1 {
		t.Fatalf("after upgrading: found %d, want 1", len(got))
	}
	// The triggers keep the new index up to date.
	id := remember(t, db, p, "deploys run nightly")
	if got := search(t, db, p, "deploying"); len(got) != 1 {
		t.Fatalf("added entry: found %d, want 1", len(got))
	}
	if err := db.Delete(context.Background(), p, id); err != nil {
		t.Fatal(err)
	}
	if got := search(t, db, p, "deploying"); len(got) != 0 {
		t.Fatalf("deleted entry: got %+v", got)
	}
	db.Close()
	if got := search(t, openTest(t, path), p, "failing test"); len(got) != 1 {
		t.Fatalf("after reopening: found %d, want 1", len(got))
	}
}

func TestStemIndexKeepsOldIndexWhenNearlyFull(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "t.db")
	db, err := open(ctx, path, 64*pageSize)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	p := addProject(t, db)
	unstemIndex(t, db)
	s := memory.NewService(db)
	for i := 0; ; i++ {
		if _, err := s.Remember(ctx, capEntry(p, i), 0); err != nil {
			if !strings.Contains(err.Error(), "database is full") {
				t.Fatal(err)
			}
			break
		}
		if i > 1000 {
			t.Fatal("cap not enforced")
		}
	}
	db.Close()

	db, err = open(ctx, path, 64*pageSize)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if done, err := stemmed(ctx, db.db); err != nil || done {
		t.Fatalf("stemmed = %v, %v, want the old index", done, err)
	}
	if got := search(t, db, p, "word"); len(got) == 0 {
		t.Error("old index finds nothing")
	}
}

// supersededAt returns when the entry was superseded, or 0 if it has no date.
func supersededAt(t *testing.T, db *DB, id int64) int64 {
	t.Helper()
	var at int64
	err := db.db.QueryRow(`SELECT COALESCE(superseded_at, 0) FROM memories WHERE id = ?`, id).Scan(&at)
	if err != nil {
		t.Fatal(err)
	}
	return at
}

func TestMigrate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "t.db")
	old, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer old.Close()
	for _, statement := range []string{oldMemories, schema, `
		INSERT INTO memories (uid, scope, kind, content, created_at, superseded_by)
		VALUES ('a', 'global', 'fact', 'port is 80', 1, 2), ('b', 'global', 'fact', 'port is 8080', 1, NULL)`,
	} {
		if _, err := old.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}

	before := time.Now().Unix()
	db := openTest(t, path)
	at := supersededAt(t, db, 1)
	if at < before || at > time.Now().Unix() {
		t.Errorf("superseded entry dated %d, want the upgrade time", at)
	}
	if got := supersededAt(t, db, 2); got != 0 {
		t.Errorf("current entry dated %d", got)
	}
	// A second open must not date anything again.
	if _, err := db.db.Exec(`UPDATE memories SET superseded_at = 7 WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	db.Close()
	db = openTest(t, path)
	if got := supersededAt(t, db, 1); got != 7 {
		t.Errorf("after reopening: dated %d, want 7", got)
	}
	var indexes int
	if err := db.db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE name = 'memories_superseded'`).Scan(&indexes); err != nil {
		t.Fatal(err)
	}
	if indexes != 1 {
		t.Errorf("%d memories_superseded indexes, want 1", indexes)
	}
	// An entry from before file_hashes has no files.
	found := search(t, db, 0, "port")
	if len(found) != 1 || len(found[0].Files) != 0 {
		t.Errorf("after upgrading: found %+v", found)
	}
}

func TestSetFiles(t *testing.T) {
	ctx := context.Background()
	db := openTest(t, filepath.Join(t.TempDir(), "t.db"))
	mine, other := addProject(t, db), addProject(t, db)
	old := remember(t, db, mine, "port is 80")
	id := remember(t, db, mine, "port is 8080")
	theirs := remember(t, db, other, "port is 22")
	if err := db.Supersede(ctx, mine, old, id); err != nil {
		t.Fatal(err)
	}
	shared := newMemory(0, "g", "port is 443")
	shared.Scope = memory.ScopeGlobal
	global, err := db.Add(ctx, shared)
	if err != nil {
		t.Fatal(err)
	}

	files := []memory.File{{Path: "a.go", Hash: "1"}, {Path: "b.go", Hash: "2"}}
	for _, target := range []int64{old, theirs, global, global + 1} {
		if ok, err := db.SetFiles(ctx, mine, target, files); ok || err != nil {
			t.Errorf("set files of #%d = %v, %v, want false", target, ok, err)
		}
	}
	if ok, err := db.SetFiles(ctx, mine, id, files); !ok || err != nil {
		t.Fatalf("set files = %v, %v", ok, err)
	}
	m, err := db.Get(ctx, mine, id)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(m.Files, files) {
		t.Errorf("files = %v, want %v", m.Files, files)
	}
	for _, target := range []int64{theirs, global} {
		project := other
		if target == global {
			project = 0
		}
		if m, err := db.Get(ctx, project, target); err != nil || len(m.Files) != 0 {
			t.Errorf("#%d: files = %v, error = %v", target, m.Files, err)
		}
	}
}

func TestFindSame(t *testing.T) {
	ctx := context.Background()
	db := openTest(t, filepath.Join(t.TempDir(), "t.db"))
	mine, other := addProject(t, db), addProject(t, db)
	id := remember(t, db, mine, "port is 80")
	remember(t, db, other, "their port")

	find := func(kind, content string) int64 {
		t.Helper()
		got, err := db.FindSame(ctx, mine, kind, content)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if got := find(memory.KindFact, "port is 80"); got != id {
		t.Errorf("got #%d, want #%d", got, id)
	}
	for _, c := range [][2]string{{"gotcha", "port is 80"}, {memory.KindFact, "port is 8"}, {memory.KindFact, "their port"}} {
		if got := find(c[0], c[1]); got != 0 {
			t.Errorf("%v: got #%d, want none", c, got)
		}
	}
	if err := db.Supersede(ctx, mine, id, remember(t, db, mine, "port is 8080")); err != nil {
		t.Fatal(err)
	}
	if got := find(memory.KindFact, "port is 80"); got != 0 {
		t.Errorf("superseded: got #%d, want none", got)
	}
}

func TestSimilar(t *testing.T) {
	ctx := context.Background()
	db := openTest(t, filepath.Join(t.TempDir(), "t.db"))
	mine, other := addProject(t, db), addProject(t, db)
	old := remember(t, db, mine, "deploy needs a token")
	current := remember(t, db, mine, "deploy needs the staging token")
	remember(t, db, mine, "the api is in go")
	remember(t, db, other, "deploy needs a token")
	if err := db.Supersede(ctx, mine, old, current); err != nil {
		t.Fatal(err)
	}

	similar := func(content string, limit int) []memory.Memory {
		t.Helper()
		got, err := db.Similar(ctx, mine, content, limit)
		if err != nil {
			t.Fatalf("similar %q: %v", content, err)
		}
		return got
	}
	// One shared word is enough to be a candidate.
	if got := similar(`never "deploy" on friday (NOT) *`, 10); len(got) != 1 || got[0].ID != current {
		t.Errorf("got %+v", got)
	}
	// Words under four characters are ignored.
	if got := similar("the api is in go - *", 10); len(got) != 0 {
		t.Errorf("short words: got %+v", got)
	}
	if got := similar("deploy", 0); len(got) != 0 {
		t.Errorf("limit 0: got %+v", got)
	}
}

func TestDeleteErasesText(t *testing.T) {
	path := filepath.Join(t.TempDir(), "t.db")
	db := openTest(t, path)
	p := addProject(t, db)
	const secret = "the password is zyzzyvaquux"
	// Neighbours make FTS5 build and merge index segments around the entry.
	for i := range 20 {
		remember(t, db, p, fmt.Sprintf("earlier note %d", i))
	}
	id := remember(t, db, p, secret)
	for i := range 20 {
		remember(t, db, p, fmt.Sprintf("later note %d", i))
	}

	if err := db.Delete(context.Background(), p, id); err != nil {
		t.Fatal(err)
	}
	if got := search(t, db, p, "zyzzyvaquux"); len(got) != 0 {
		t.Fatalf("got %+v", got)
	}
	// The database is still open, so the WAL file has not been removed.
	for _, name := range []string{path, path + "-wal"} {
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		// The index may share a prefix with the previous word, so look for a tail.
		if bytes.Contains(data, []byte("zzyvaquux")) {
			t.Errorf("%s still contains the deleted text", filepath.Base(name))
		}
	}
	if len(search(t, db, p, "later note")) == 0 {
		t.Error("other memories are gone")
	}
}

func TestDeleteOnlyInOwnProject(t *testing.T) {
	db := openTest(t, filepath.Join(t.TempDir(), "t.db"))
	mine, other := addProject(t, db), addProject(t, db)
	id := remember(t, db, other, "their note")

	for _, target := range []int64{id, id + 1} {
		if err := db.Delete(context.Background(), mine, target); !errors.Is(err, memory.ErrNotFound) {
			t.Errorf("delete #%d: %v, want ErrNotFound", target, err)
		}
	}
	if len(search(t, db, other, "note")) != 1 {
		t.Error("another project's memory was deleted")
	}
}

// capEntry is large and different from the others, so that it is not skipped as
// a duplicate.
func capEntry(project int64, i int) memory.Memory {
	return memory.Memory{ProjectID: project, Content: fmt.Sprintf("%s%d", strings.Repeat("word ", 100), i)}
}

func TestDeleteAtDiskCap(t *testing.T) {
	db, err := open(context.Background(), filepath.Join(t.TempDir(), "t.db"), 64*pageSize)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	p := addProject(t, db)
	s := memory.NewService(db)

	var ids []int64
	for {
		saved, err := s.Remember(context.Background(), capEntry(p, len(ids)), 0)
		if err != nil {
			if !strings.Contains(err.Error(), "database is full") {
				t.Fatal(err)
			}
			break
		}
		ids = append(ids, saved.ID)
		if len(ids) > 1000 {
			t.Fatal("cap not enforced")
		}
	}
	for _, id := range ids {
		if err := db.Delete(context.Background(), p, id); err != nil {
			t.Fatalf("delete #%d of %d: %v", id, len(ids), err)
		}
	}
}

func TestPurge(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "t.db")
	db := openTest(t, path)
	mine, other := addProject(t, db), addProject(t, db)
	const secret = "the password is zyzzyvaquux"
	// supersede saves an entry, replaces it and returns its id.
	supersede := func(project int64, content string) int64 {
		t.Helper()
		old := remember(t, db, project, content)
		if err := db.Supersede(ctx, project, old, remember(t, db, project, "after "+content)); err != nil {
			t.Fatal(err)
		}
		return old
	}
	purge := func(before time.Time, dryRun bool, want int) {
		t.Helper()
		if got, err := db.Purge(ctx, before, dryRun); got != want || err != nil {
			t.Fatalf("purge before %v, dry run %v: %d, %v, want %d", before, dryRun, got, err, want)
		}
	}
	purge(time.Time{}, false, 0)

	dates := map[int64]int64{ // 0 is no date.
		supersede(mine, secret):            100,
		supersede(other, "their old note"): 100,
		supersede(mine, "recent note"):     300,
		supersede(mine, "undated note"):    0,
	}
	// Dated after every save, which would purge entries this old.
	for id, at := range dates {
		if _, err := db.db.Exec(`UPDATE memories SET superseded_at = NULLIF(?, 0) WHERE id = ?`, at, id); err != nil {
			t.Fatal(err)
		}
	}
	all := count(t, db)

	purge(time.Unix(200, 0), true, 2)
	purge(time.Time{}, true, 4)
	if n := count(t, db); n != all {
		t.Fatalf("dry run left %d of %d", n, all)
	}
	purge(time.Unix(200, 0), false, 2)
	if n := count(t, db); n != all-2 {
		t.Fatalf("%d memories, want %d", n, all-2)
	}
	// The database is still open, so the WAL file has not been removed.
	for _, name := range []string{path, path + "-wal"} {
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		// The replacement holds the same words, so look for the whole old entry.
		if bytes.Count(data, []byte(secret)) != bytes.Count(data, []byte("after "+secret)) {
			t.Errorf("%s still contains the purged text", filepath.Base(name))
		}
	}
	purge(time.Time{}, false, 2)
	// Only the four replacements, all active, are left.
	if n := count(t, db); n != 4 {
		t.Errorf("%d memories, want 4", n)
	}
}

func TestPurgeErasesWords(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "t.db")
	db := openTest(t, path)
	p := addProject(t, db)
	for i := range 20 {
		remember(t, db, p, fmt.Sprintf("earlier note %d", i))
	}
	old := remember(t, db, p, "the password is zyzzyvaquux")
	for i := range 20 {
		remember(t, db, p, fmt.Sprintf("later note %d", i))
	}
	if err := db.Supersede(ctx, p, old, remember(t, db, p, "no password any more")); err != nil {
		t.Fatal(err)
	}
	if n, err := db.Purge(ctx, time.Time{}, false); n != 1 || err != nil {
		t.Fatalf("purged %d, %v", n, err)
	}
	for _, name := range []string{path, path + "-wal"} {
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		// The index may share a prefix with the previous word, so look for a tail.
		if bytes.Contains(data, []byte("zzyvaquux")) {
			t.Errorf("%s still contains the purged text", filepath.Base(name))
		}
	}
}

func TestPurgeAtDiskCap(t *testing.T) {
	ctx := context.Background()
	db, err := open(ctx, filepath.Join(t.TempDir(), "t.db"), 64*pageSize)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	p := addProject(t, db)
	s := memory.NewService(db)

	var ids []int64
	for {
		saved, err := s.Remember(ctx, capEntry(p, len(ids)), 0)
		if err != nil {
			if !strings.Contains(err.Error(), "database is full") {
				t.Fatal(err)
			}
			break
		}
		ids = append(ids, saved.ID)
		if len(ids) > 1000 {
			t.Fatal("cap not enforced")
		}
	}
	// Superseding updates rows in place, so it works on a full database.
	for _, id := range ids[:len(ids)-1] {
		if err := db.Supersede(ctx, p, id, ids[len(ids)-1]); err != nil {
			t.Fatalf("supersede #%d: %v", id, err)
		}
	}
	if n, err := db.Purge(ctx, time.Time{}, false); n != len(ids)-1 || err != nil {
		t.Fatalf("purged %d of %d, %v", n, len(ids)-1, err)
	}
	if _, err := s.Remember(ctx, capEntry(p, len(ids)), 0); err != nil {
		t.Fatalf("saving after a purge: %v", err)
	}
}

func addAlias(t *testing.T, db *DB, id int64, kind, value string) {
	t.Helper()
	if _, err := db.db.Exec(`INSERT INTO project_aliases (kind, value, project_id) VALUES (?, ?, ?)`,
		kind, value, id); err != nil {
		t.Fatal(err)
	}
}

func TestForgetProject(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "t.db")
	db := openTest(t, path)
	mine, other, bare := addProject(t, db), addProject(t, db), addProject(t, db)
	addAlias(t, db, mine, project.KindPath, "/src/zyzzyvapath")
	addAlias(t, db, mine, project.KindGitDir, "/src/zyzzyvapath/.git")
	addAlias(t, db, mine, project.KindOrigin, "https://example.com/o/shared")
	addAlias(t, db, other, project.KindPath, "/src/other")

	old := remember(t, db, mine, "the password is zyzzyvaquux")
	if err := db.Supersede(ctx, mine, old, remember(t, db, mine, "no password any more")); err != nil {
		t.Fatal(err)
	}
	remember(t, db, mine, "the api is in go")
	remember(t, db, other, "their note")
	global, err := memory.NewService(db).Remember(ctx, memory.Memory{ProjectID: mine, Scope: memory.ScopeGlobal, Content: "global note"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	all := count(t, db)

	want := ForgottenProject{Memories: 2, Superseded: 1, Aliases: []project.Alias{
		{Kind: project.KindGitDir, Value: "/src/zyzzyvapath/.git"},
		{Kind: project.KindOrigin, Value: "https://example.com/o/shared"},
		{Kind: project.KindPath, Value: "/src/zyzzyvapath"},
	}}
	forget := func(name, dir string, dryRun bool) {
		t.Helper()
		got, err := db.ForgetProject(ctx, name, dir, dryRun)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("forget %q, %q: %+v, %v, want %+v", name, dir, got, err, want)
		}
	}
	forget("https://example.com/o/shared", "", true)
	forget("/src/zyzzyvapath/.git", "", true)
	// Named by a folder that holds the git directory.
	forget("x", "/src/zyzzyvapath", true)
	if n := count(t, db); n != all {
		t.Fatalf("dry run left %d of %d", n, all)
	}

	// A project with aliases is not named by its number.
	for _, name := range []string{"/src", "global", "", fmt.Sprintf("project %d", mine)} {
		if _, err := db.ForgetProject(ctx, name, "", false); err == nil || !strings.Contains(err.Error(), "no project") {
			t.Errorf("%q: %v, want no project", name, err)
		}
	}
	if _, err := db.ForgetProject(ctx, "/src/other", "/src/zyzzyvapath", false); err == nil ||
		!strings.Contains(err.Error(), "more than one") {
		t.Errorf("ambiguous: %v", err)
	}
	if n := count(t, db); n != all {
		t.Fatalf("failures left %d of %d", n, all)
	}

	forget("/src/zyzzyvapath", "/src/zyzzyvapath", false)
	if n := count(t, db); n != 2 {
		t.Errorf("%d memories, want 2", n)
	}
	if got := search(t, db, other, "note"); len(got) != 2 {
		t.Errorf("other and global: %+v", got)
	}
	if _, err := db.Get(ctx, other, global.ID); err != nil {
		t.Errorf("global: %v", err)
	}
	// The database is still open, so the WAL file has not been removed.
	for _, name := range []string{path, path + "-wal"} {
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		// The index may share a prefix with the previous word, so look for a tail.
		for _, tail := range []string{"zzyvaquux", "zzyvapath"} {
			if bytes.Contains(data, []byte(tail)) {
				t.Errorf("%s still contains %s", filepath.Base(name), tail)
			}
		}
	}
	// An agent still running keeps the old id.
	if _, err := db.Add(ctx, memory.Memory{ProjectID: mine, UID: "late", Scope: memory.ScopeProject,
		Kind: memory.KindFact, Content: "late"}); err == nil {
		t.Error("add to a forgotten project: want an error")
	}

	want = ForgottenProject{}
	forget(fmt.Sprintf("project %d", bare), "", false)
}

func TestForgetProjectAtDiskCap(t *testing.T) {
	ctx := context.Background()
	db, err := open(ctx, filepath.Join(t.TempDir(), "t.db"), 64*pageSize)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	p := addProject(t, db)
	s := memory.NewService(db)

	n := 0
	for ; ; n++ {
		if _, err := s.Remember(ctx, capEntry(p, n), 0); err != nil {
			if !strings.Contains(err.Error(), "database is full") {
				t.Fatal(err)
			}
			break
		}
		if n > 1000 {
			t.Fatal("cap not enforced")
		}
	}
	got, err := db.ForgetProject(ctx, fmt.Sprintf("project %d", p), "", false)
	if got.Memories != n || err != nil {
		t.Fatalf("forgot %d of %d, %v", got.Memories, n, err)
	}
}

func TestDiskCap(t *testing.T) {
	path := filepath.Join(t.TempDir(), "t.db")
	db, err := open(context.Background(), path, 64*pageSize)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	p := addProject(t, db)
	s := memory.NewService(db)

	for i := 0; ; i++ {
		_, err := s.Remember(context.Background(), capEntry(p, i), 0)
		if err != nil {
			if msg := err.Error(); !strings.Contains(msg, "database is full") || !strings.Contains(msg, "inktrace prune") {
				t.Fatal(err)
			}
			return
		}
		if i > 1000 {
			t.Fatal("cap not enforced")
		}
	}
}

func TestDefaultPragmas(t *testing.T) {
	db := openTest(t, filepath.Join(t.TempDir(), "t.db"))
	for pragma, want := range map[string]string{
		"journal_mode": "wal", "page_size": "4096", "max_page_count": "25600",
		"journal_size_limit": "4194304", "busy_timeout": "5000", "foreign_keys": "1",
		"secure_delete": "1",
	} {
		var got string
		if err := db.db.QueryRow("PRAGMA " + pragma).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("%s = %s, want %s", pragma, got, want)
		}
	}
}

const writerEnv = "INKTRACE_TEST_WRITER_DB"

const (
	writers = 8
	writes  = 50
)

// TestWriterProcess is the body of one child of TestConcurrentProcesses.
func TestWriterProcess(t *testing.T) {
	path := os.Getenv(writerEnv)
	if path == "" {
		t.Skip("only runs as a child process")
	}
	db := openTest(t, path)
	for i := range writes {
		// Every child uses project 1; the first to arrive creates it.
		if _, err := db.db.Exec(`INSERT OR IGNORE INTO projects (id) VALUES (1)`); err != nil {
			t.Fatal(err)
		}
		remember(t, db, 1, fmt.Sprintf("shared note %d from %d", i, os.Getpid()))
	}
}

func TestConcurrentProcesses(t *testing.T) {
	// The file does not exist yet, so the children also race to create it.
	path := filepath.Join(t.TempDir(), "t.db")
	var cmds []*exec.Cmd
	var outputs []*strings.Builder
	for range writers {
		cmd := exec.Command(os.Args[0], "-test.run=^TestWriterProcess$")
		cmd.Env = append(os.Environ(), writerEnv+"="+path)
		out := &strings.Builder{}
		cmd.Stdout, cmd.Stderr = out, out
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		cmds, outputs = append(cmds, cmd), append(outputs, out)
	}
	for i, cmd := range cmds {
		if err := cmd.Wait(); err != nil {
			t.Errorf("writer %d: %v\n%s", i, err, outputs[i])
		}
	}
	var n int
	if err := openTest(t, path).db.QueryRow(`SELECT count(*) FROM memories`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != writers*writes {
		t.Fatalf("%d memories, want %d", n, writers*writes)
	}
}

func TestRecent(t *testing.T) {
	ctx := context.Background()
	db := openTest(t, filepath.Join(t.TempDir(), "db"))
	mine, other := addProject(t, db), addProject(t, db)
	add := func(project int64, uid, kind string) int64 {
		t.Helper()
		m := newMemory(project, uid, "entry "+uid)
		m.Kind = kind
		id, err := db.Add(ctx, m)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	old := add(mine, "u1", "decision")
	fact := add(mine, "u2", memory.KindFact)
	decision := add(mine, "u3", "decision")
	add(other, "u4", "decision")
	if _, err := db.db.Exec(`UPDATE memories SET superseded_by = ? WHERE id = ?`, decision, old); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name  string
		kinds []string
		limit int
		want  []int64
	}{
		{"all kinds", nil, 10, []int64{decision, fact}},
		{"one kind", []string{memory.KindFact}, 10, []int64{fact}},
		{"two kinds", []string{memory.KindFact, "decision"}, 10, []int64{decision, fact}},
		{"limit", nil, 1, []int64{decision}},
		{"no limit left", nil, 0, nil},
	} {
		found, err := db.Recent(ctx, mine, tc.kinds, tc.limit)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		var ids []int64
		for _, m := range found {
			ids = append(ids, m.ID)
		}
		if !slices.Equal(ids, tc.want) {
			t.Errorf("%s: ids = %v, want %v", tc.name, ids, tc.want)
		}
	}
}

func TestRecentSortsByCreation(t *testing.T) {
	ctx := context.Background()
	db := openTest(t, filepath.Join(t.TempDir(), "db"))
	p := addProject(t, db)
	add := func(uid string, created int64) int64 {
		t.Helper()
		m := newMemory(p, uid, "entry "+uid)
		m.CreatedAt = time.Unix(created, 0)
		id, err := db.Add(ctx, m)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	newer := add("u1", 2000)
	older := add("u2", 1000)

	found, err := db.Recent(ctx, p, nil, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 2 || found[0].ID != newer || found[1].ID != older {
		t.Errorf("got %+v, want #%d then #%d", found, newer, older)
	}
}

func TestFindProject(t *testing.T) {
	ctx := context.Background()
	db := openTest(t, filepath.Join(t.TempDir(), "db"))
	path := project.Alias{Kind: project.KindPath, Value: "/a"}
	origin := project.Alias{Kind: project.KindOrigin, Value: "host/a"}
	rows := func() (n int) {
		t.Helper()
		err := db.db.QueryRow(`SELECT (SELECT count(*) FROM projects) +
			(SELECT count(*) FROM project_aliases)`).Scan(&n)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}

	if id, err := db.FindProject(ctx, []project.Alias{path}); id != 0 || err != nil || rows() != 0 {
		t.Fatalf("unknown: id %d, err %v, rows %d", id, err, rows())
	}
	first, err := db.ResolveProject(ctx, []project.Alias{path, origin})
	if err != nil {
		t.Fatal(err)
	}
	second, err := db.ResolveProject(ctx, []project.Alias{{Kind: project.KindPath, Value: "/b"}})
	if err != nil {
		t.Fatal(err)
	}
	before := rows()

	gitDir := project.Alias{Kind: project.KindGitDir, Value: "/new/.git"}
	if id, err := db.FindProject(ctx, []project.Alias{gitDir, origin}); id != first || err != nil {
		t.Errorf("known: id %d, err %v, want %d", id, err, first)
	}
	for name, aliases := range map[string][]project.Alias{
		"two projects": {path, {Kind: project.KindPath, Value: "/b"}},
		"other origin": {path, {Kind: project.KindOrigin, Value: "host/b"}},
		"none":         nil,
	} {
		if id, err := db.FindProject(ctx, aliases); err == nil {
			t.Errorf("%s: id %d, want error (projects %d, %d)", name, id, first, second)
		}
	}
	if after := rows(); after != before {
		t.Errorf("rows went from %d to %d", before, after)
	}
}

func TestLinkProject(t *testing.T) {
	ctx := context.Background()
	path := func(v string) project.Alias { return project.Alias{Kind: project.KindPath, Value: v} }
	gitDir := func(v string) project.Alias { return project.Alias{Kind: project.KindGitDir, Value: v} }
	origin := func(v string) project.Alias { return project.Alias{Kind: project.KindOrigin, Value: v} }
	moved := []project.Alias{gitDir("/new/.git"), path("/new")}

	// setup returns a database with a project at /a and an unrelated one at /ab.
	setup := func(t *testing.T, extra ...project.Alias) (db *DB, old, third int64) {
		t.Helper()
		db = openTest(t, filepath.Join(t.TempDir(), "db"))
		resolve := func(aliases ...project.Alias) int64 {
			id, err := db.ResolveProject(ctx, aliases)
			if err != nil {
				t.Fatal(err)
			}
			return id
		}
		old = resolve(append([]project.Alias{gitDir("/a/.git"), path("/a")}, extra...)...)
		resolve(gitDir("/a/.git"), path("/a/worktree"))
		third = resolve(path("/ab"))
		remember(t, db, old, "kept at the old path")
		remember(t, db, third, "someone else's")
		return db, old, third
	}
	dump := func(t *testing.T, db *DB) string {
		t.Helper()
		var s string
		err := db.db.QueryRow(`SELECT
			(SELECT group_concat(id) FROM projects) || ';' ||
			(SELECT group_concat(kind || ' ' || value || ' ' || project_id) FROM
				(SELECT * FROM project_aliases ORDER BY kind, value)) || ';' ||
			(SELECT group_concat(id || ' ' || project_id) FROM memories)`).Scan(&s)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	// check fails unless the folder and only it leads to old, leaving third alone.
	check := func(t *testing.T, db *DB, old, third int64, memories int) {
		t.Helper()
		for _, a := range moved {
			if id, err := db.FindProject(ctx, []project.Alias{a}); id != old || err != nil {
				t.Errorf("%v: project %d, %v, want %d", a, id, err, old)
			}
		}
		for _, a := range []project.Alias{gitDir("/a/.git"), path("/a"), path("/a/worktree")} {
			if id, err := db.FindProject(ctx, []project.Alias{a}); id != 0 || err != nil {
				t.Errorf("%v: project %d, %v, want none", a, id, err)
			}
		}
		if id, err := db.FindProject(ctx, []project.Alias{path("/ab")}); id != third || err != nil {
			t.Errorf("/ab: project %d, %v, want %d", id, err, third)
		}
		if n := len(search(t, db, third, "someone")); n != 1 {
			t.Errorf("third project has %d memories", n)
		}
		var projects, mine int
		err := db.db.QueryRow(`SELECT (SELECT count(*) FROM projects),
			(SELECT count(*) FROM memories WHERE project_id = ?)`, old).Scan(&projects, &mine)
		if err != nil {
			t.Fatal(err)
		}
		if projects != 2 || mine != memories {
			t.Errorf("projects %d, memories %d, want 2 and %d", projects, mine, memories)
		}
	}

	t.Run("unused folder", func(t *testing.T) {
		db, old, third := setup(t)
		if n, err := db.LinkProject(ctx, "/a", moved, false); n != 0 || err != nil {
			t.Fatal(n, err)
		}
		check(t, db, old, third, 1)
		if _, err := db.LinkProject(ctx, "/a", moved, false); err == nil {
			t.Error("linking again succeeded")
		}
	})
	t.Run("empty project", func(t *testing.T) {
		db, old, third := setup(t)
		if _, err := db.ResolveProject(ctx, moved); err != nil {
			t.Fatal(err)
		}
		if n, err := db.LinkProject(ctx, "/a", moved, false); n != 0 || err != nil {
			t.Fatal(n, err)
		}
		check(t, db, old, third, 1)
	})
	t.Run("merge", func(t *testing.T) {
		db, old, third := setup(t)
		own, err := db.ResolveProject(ctx, moved)
		if err != nil {
			t.Fatal(err)
		}
		remember(t, db, own, "first at the new path")
		remember(t, db, own, "kept at the old path")
		before := dump(t, db)
		_, err = db.LinkProject(ctx, "/a", moved, false)
		if err == nil || !strings.Contains(err.Error(), "(2)") || !strings.Contains(err.Error(), "--merge") {
			t.Errorf("refusal: %v", err)
		}
		if after := dump(t, db); after != before {
			t.Errorf("database changed:\n%s\n%s", before, after)
		}
		if n, err := db.LinkProject(ctx, "/a", moved, true); n != 2 || err != nil {
			t.Fatal(n, err)
		}
		check(t, db, old, third, 3)
		if n := len(search(t, db, old, "path")); n != 3 {
			t.Errorf("search found %d memories", n)
		}
	})
	t.Run("same origin", func(t *testing.T) {
		db, old, third := setup(t, origin("host/a"))
		aliases := append(slices.Clone(moved), origin("host/a"))
		if n, err := db.LinkProject(ctx, "/a", aliases, false); n != 0 || err != nil {
			t.Fatal(n, err)
		}
		check(t, db, old, third, 1)
	})
	t.Run("failures", func(t *testing.T) {
		db, _, _ := setup(t, origin("host/a"))
		// The folder's own project has another origin.
		if _, err := db.ResolveProject(ctx, []project.Alias{path("/fork"), origin("host/b")}); err != nil {
			t.Fatal(err)
		}
		before := dump(t, db)
		for name, tc := range map[string]struct {
			old     string
			aliases []project.Alias
		}{
			"unknown path":    {"/nowhere", moved},
			"subfolder":       {"/a/sub", moved},
			"no aliases":      {"/a", nil},
			"new origin":      {"/a", append(slices.Clone(moved), origin("host/b"))},
			"recorded origin": {"/a", []project.Alias{path("/fork")}},
		} {
			for _, merge := range []bool{false, true} {
				if _, err := db.LinkProject(ctx, tc.old, tc.aliases, merge); err == nil {
					t.Errorf("%s, merge %v: no error", name, merge)
				}
			}
		}
		if after := dump(t, db); after != before {
			t.Errorf("database changed:\n%s\n%s", before, after)
		}
	})
}

func TestGlobal(t *testing.T) {
	ctx := context.Background()
	db := openTest(t, filepath.Join(t.TempDir(), "t.db"))
	mine, other := addProject(t, db), addProject(t, db)
	newGlobal := func(uid, content string) memory.Memory {
		m := newMemory(mine, uid, content)
		m.Scope = memory.ScopeGlobal
		return m
	}
	ids := func(found []memory.Memory, err error) []int64 {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		var got []int64
		for _, m := range found {
			if (m.Scope == memory.ScopeGlobal) != (m.ProjectID == 0) {
				t.Errorf("scope and project disagree: %+v", m)
			}
			got = append(got, m.ID)
		}
		slices.Sort(got)
		return got
	}

	global, err := db.Add(ctx, newGlobal("g1", "prefer small diffs"))
	if err != nil {
		t.Fatal(err)
	}
	local := remember(t, db, mine, "small binary")
	theirs := remember(t, db, other, "small secret")

	// Every read gives the project's entries and the global ones, never
	// another project's; project 0 gives the global ones only.
	for project, want := range map[int64][]int64{mine: {global, local}, other: {global, theirs}, 0: {global}} {
		for name, got := range map[string][]int64{
			"search":  ids(db.Search(ctx, project, "small", 10)),
			"similar": ids(db.Similar(ctx, project, "small", 10)),
			"recent":  ids(db.Recent(ctx, project, nil, 10)),
			"kinds":   ids(db.Recent(ctx, project, []string{memory.KindFact}, 10)),
		} {
			if !slices.Equal(got, want) {
				t.Errorf("%s of project %d: ids = %v, want %v", name, project, got, want)
			}
		}
		id, err := db.FindSame(ctx, project, memory.KindFact, "prefer small diffs")
		if err != nil || id != global {
			t.Errorf("find from project %d: #%d, %v", project, id, err)
		}
	}
	if id, err := db.FindSame(ctx, 0, memory.KindFact, "small binary"); id != 0 || err != nil {
		t.Errorf("find a project entry from project 0: #%d, %v", id, err)
	}

	// A project entry cannot supersede a global one.
	before := count(t, db)
	if err := db.Supersede(ctx, mine, global, local); !errors.Is(err, memory.ErrNotFound) {
		t.Errorf("supersede a global entry: %v, want ErrNotFound", err)
	}
	if _, err := db.Replace(ctx, newMemory(mine, "u1", "prefer large diffs"), global); !errors.Is(err, memory.ErrNotFound) {
		t.Errorf("replace a global entry: %v, want ErrNotFound", err)
	}
	if n := count(t, db); n != before {
		t.Errorf("%d memories after failed replace, want %d", n, before)
	}

	// A global entry supersedes a global one, or one of its own project.
	if _, err := db.Replace(ctx, newGlobal("g2", "secret"), theirs); !errors.Is(err, memory.ErrNotFound) {
		t.Errorf("replace another project's entry: %v, want ErrNotFound", err)
	}
	second, err := db.Replace(ctx, newGlobal("g3", "prefer tiny diffs"), global)
	if err != nil {
		t.Fatal(err)
	}
	promoted, err := db.Replace(ctx, newGlobal("g4", "small binary everywhere"), local)
	if err != nil {
		t.Fatal(err)
	}
	if got := ids(db.Recent(ctx, mine, nil, 10)); !slices.Equal(got, []int64{second, promoted}) {
		t.Errorf("after superseding: ids = %v", got)
	}

	// Any project can delete a global entry.
	if err := db.Delete(ctx, other, second); err != nil {
		t.Fatal(err)
	}
	if err := db.Delete(ctx, 0, promoted); err != nil {
		t.Fatal(err)
	}
	if err := db.Delete(ctx, 0, theirs); !errors.Is(err, memory.ErrNotFound) {
		t.Errorf("delete a project entry from project 0: %v, want ErrNotFound", err)
	}
}

func TestGet(t *testing.T) {
	ctx := context.Background()
	db := openTest(t, filepath.Join(t.TempDir(), "t.db"))
	mine, other := addProject(t, db), addProject(t, db)
	local := remember(t, db, mine, "small binary")
	theirs := remember(t, db, other, "small secret")
	old := remember(t, db, mine, "port is 80")
	current := remember(t, db, mine, "port is 8080")
	if err := db.Supersede(ctx, mine, old, current); err != nil {
		t.Fatal(err)
	}
	shared := newMemory(mine, "g1", "prefer small diffs")
	shared.Scope = memory.ScopeGlobal
	global, err := db.Add(ctx, shared)
	if err != nil {
		t.Fatal(err)
	}

	for name, tt := range map[string]struct {
		project, id int64
		want        string
	}{
		"own":                 {mine, local, "small binary"},
		"global":              {other, global, "prefer small diffs"},
		"global, no project":  {0, global, "prefer small diffs"},
		"another project's":   {mine, theirs, ""},
		"project, no project": {0, local, ""},
		"superseded":          {mine, old, ""},
		"missing":             {mine, 999, ""},
	} {
		got, err := db.Get(ctx, tt.project, tt.id)
		if tt.want == "" {
			if !errors.Is(err, memory.ErrNotFound) {
				t.Errorf("%s: %+v, %v, want ErrNotFound", name, got, err)
			}
			continue
		}
		if err != nil || got.ID != tt.id || got.Content != tt.want {
			t.Errorf("%s: %+v, %v", name, got, err)
		}
	}
}

func TestSearchAll(t *testing.T) {
	ctx := context.Background()
	db := openTest(t, filepath.Join(t.TempDir(), "t.db"))
	alias := func(kind, value string) project.Alias { return project.Alias{Kind: kind, Value: value} }
	resolve := func(aliases ...project.Alias) int64 {
		t.Helper()
		id, err := db.ResolveProject(ctx, aliases)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	origin := alias(project.KindOrigin, "host/a")
	a := resolve(alias(project.KindGitDir, "/a/.git"), alias(project.KindPath, "/a"), origin)
	resolve(alias(project.KindPath, "/a2"), origin) // a later clone of a
	b := resolve(alias(project.KindGitDir, "/b/.git"), alias(project.KindOrigin, "host/b"))
	c := resolve(alias(project.KindOrigin, "host/c"))
	bare := addProject(t, db)

	want := map[int64]string{
		remember(t, db, a, "shared word in a"):       "/a2",
		remember(t, db, b, "shared word in b"):       "/b/.git",
		remember(t, db, c, "shared word in c"):       "host/c",
		remember(t, db, bare, "shared word unnamed"): fmt.Sprintf("project %d", bare),
	}
	global, err := memory.NewService(db).Remember(ctx,
		memory.Memory{Scope: memory.ScopeGlobal, ProjectID: a, Content: "shared word everywhere"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	want[global.ID] = ""
	old := remember(t, db, a, "shared word outdated")
	next := newMemory(a, "next", "replacement")
	if _, err := db.Replace(ctx, next, old); err != nil {
		t.Fatal(err)
	}

	found, err := db.SearchAll(ctx, "shared word", 10)
	if err != nil {
		t.Fatal(err)
	}
	got := map[int64]string{}
	for _, m := range found {
		got[m.ID] = m.Project
	}
	if !maps.Equal(got, want) {
		t.Errorf("projects by id = %v, want %v", got, want)
	}
	if limited, err := db.SearchAll(ctx, "shared", 2); err != nil || len(limited) != 2 {
		t.Errorf("limit 2 gave %d entries, %v", len(limited), err)
	}
	if none, err := db.SearchAll(ctx, "?!", 10); err != nil || len(none) != 0 {
		t.Errorf("wordless query gave %v, %v", none, err)
	}

	for id, name := range want {
		if m, err := db.GetAny(ctx, id); err != nil || m.Project != name {
			t.Errorf("GetAny(%d) = %q, %v, want %q", id, m.Project, err, name)
		}
	}
}

func TestProjects(t *testing.T) {
	ctx := context.Background()
	db := openTest(t, filepath.Join(t.TempDir(), "t.db"))
	if got, err := db.Projects(ctx); err != nil || len(got) != 0 {
		t.Fatalf("empty database gave %v, %v", got, err)
	}
	alias := func(kind, value string) project.Alias { return project.Alias{Kind: kind, Value: value} }
	resolve := func(aliases ...project.Alias) int64 {
		t.Helper()
		id, err := db.ResolveProject(ctx, aliases)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	day := func(n int) time.Time { return time.Date(2026, 1, n, 0, 0, 0, 0, time.UTC) }
	add := func(projectID int64, content string, created time.Time) int64 {
		t.Helper()
		m := newMemory(projectID, content, content)
		m.CreatedAt = created
		if projectID == 0 {
			m.Scope = memory.ScopeGlobal
		}
		id, err := db.Add(ctx, m)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	origin := alias(project.KindOrigin, "host/a")
	a := resolve(alias(project.KindGitDir, "/a/.git"), alias(project.KindPath, "/a"), origin)
	resolve(alias(project.KindPath, "/a2"), origin) // a later clone of a
	b := resolve(alias(project.KindGitDir, "/b/.git"), alias(project.KindOrigin, "host/b"))
	bare := addProject(t, db)
	resolve(alias(project.KindPath, "/empty"))

	add(0, "newest of all", day(9))
	add(a, "first", day(3))
	old := add(a, "outdated", day(8))
	next := newMemory(a, "next", "replacement")
	next.CreatedAt = day(2)
	if _, err := db.Replace(ctx, next, old); err != nil {
		t.Fatal(err)
	}
	add(b, "in b", day(5))
	add(bare, "unnamed", day(3)) // as new as a, with a higher id

	got, err := db.Projects(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := []memory.ProjectCount{
		{Name: "/b/.git", Count: 1, Latest: day(5)},
		{Name: fmt.Sprintf("project %d", bare), Count: 1, Latest: day(3)},
		{Name: "/a2", Count: 2, Latest: day(3)},
		{Name: "", Count: 1, Latest: day(9)},
	}
	if !slices.Equal(got, want) {
		t.Errorf("projects = %v, want %v", got, want)
	}
}

func TestGetAnyMissing(t *testing.T) {
	ctx := context.Background()
	db := openTest(t, filepath.Join(t.TempDir(), "t.db"))
	mine := addProject(t, db)
	old := remember(t, db, mine, "outdated")
	if _, err := db.Replace(ctx, newMemory(mine, "next", "replacement"), old); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{old, 999} {
		if _, err := db.GetAny(ctx, id); !errors.Is(err, memory.ErrNotFound) {
			t.Errorf("GetAny(%d) error = %v, want ErrNotFound", id, err)
		}
	}
}
