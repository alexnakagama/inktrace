package store

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/alexnakagama/inktrace/internal/memory"
	"github.com/alexnakagama/inktrace/internal/project"
)

func pathAlias(v string) project.Alias   { return project.Alias{Kind: project.KindPath, Value: v} }
func gitAlias(v string) project.Alias    { return project.Alias{Kind: project.KindGitDir, Value: v} }
func originAlias(v string) project.Alias { return project.Alias{Kind: project.KindOrigin, Value: v} }

func TestImportProject(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name    string
		uids    []string
		aliases []project.Alias
		// want names a local project, or is "new" or "unclear".
		want string
		// stored are the aliases of a new project.
		stored []project.Alias
	}{
		{name: "uid beats aliases", uids: []string{"new", "u-plain"}, aliases: []project.Alias{originAlias("host:a")}, want: "plain"},
		{name: "uids in two projects", uids: []string{"u-plain", "u-remote"}, aliases: []project.Alias{originAlias("host:a")}, want: "unclear"},
		{name: "portable origin", aliases: []project.Alias{pathAlias("/src/plain"), originAlias("host:a")}, want: "remote"},
		{name: "unknown origin ignores paths", aliases: []project.Alias{pathAlias("/src/plain"), originAlias("host:new")},
			want: "new", stored: []project.Alias{originAlias("host:new")}},
		{name: "path", aliases: []project.Alias{pathAlias("/src/plain")}, want: "plain"},
		{name: "git dir", aliases: []project.Alias{pathAlias("/elsewhere"), gitAlias("/src/plain/.git")}, want: "plain"},
		{name: "two paths", aliases: []project.Alias{pathAlias("/src/plain"), gitAlias("/src/local/.git")}, want: "unclear"},
		{name: "path of a remote project", aliases: []project.Alias{pathAlias("/src/remote")}, want: "unclear"},
		{name: "local origin is not matched", aliases: []project.Alias{pathAlias("/src/new"), originAlias("/srv/bare")},
			want: "new", stored: []project.Alias{pathAlias("/src/new")}},
		{name: "local origins do not block a path", aliases: []project.Alias{pathAlias("/src/local")}, want: "local"},
		{name: "only a local origin", aliases: []project.Alias{originAlias("/srv/bare")}, want: "unclear"},
		{name: "unknown path", aliases: []project.Alias{pathAlias("/src/new"), gitAlias("/src/new/.git")},
			want: "new", stored: []project.Alias{pathAlias("/src/new"), gitAlias("/src/new/.git")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := openTest(t, filepath.Join(t.TempDir(), "t.db"))
			ids := map[string]int64{
				"plain":  resolve(t, db, pathAlias("/src/plain"), gitAlias("/src/plain/.git")),
				"remote": resolve(t, db, pathAlias("/src/remote"), originAlias("host:a")),
				"local":  resolve(t, db, pathAlias("/src/local"), gitAlias("/src/local/.git"), originAlias("/srv/bare")),
			}
			remember(t, db, ids["plain"], "one")
			remember(t, db, ids["remote"], "two")
			if _, err := db.db.Exec(`UPDATE memories SET uid = CASE project_id WHEN ? THEN 'u-plain' ELSE 'u-remote' END`,
				ids["plain"]); err != nil {
				t.Fatal(err)
			}
			p := memory.ExportedProject{Aliases: tc.aliases}
			for _, uid := range tc.uids {
				p.Memories = append(p.Memories, memory.ExportedMemory{UID: uid})
			}

			tx, err := db.db.BeginTx(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback()
			id, unclear, err := importProject(ctx, tx, p)
			if err != nil {
				t.Fatal(err)
			}
			if unclear != (tc.want == "unclear") {
				t.Fatalf("unclear = %v, id = %d", unclear, id)
			}
			switch tc.want {
			case "unclear":
			case "new":
				if id <= ids["local"] {
					t.Fatalf("id = %d, want a new project", id)
				}
				stored, err := projectAliases(ctx, tx, id)
				if err != nil || !slices.Equal(stored, tc.stored) {
					t.Errorf("aliases = %v, %v; want %v", stored, err, tc.stored)
				}
			default:
				if id != ids[tc.want] {
					t.Errorf("id = %d, want %s (%d)", id, tc.want, ids[tc.want])
				}
			}
			var aliases int
			if err := tx.QueryRow(`SELECT count(*) FROM project_aliases`).Scan(&aliases); err != nil {
				t.Fatal(err)
			}
			if tc.want != "new" && aliases != 7 {
				t.Errorf("%d aliases, want the 7 there were", aliases)
			}
		})
	}
}

// exportOf returns the database's export as read back from a file.
func exportOf(t *testing.T, db *DB) memory.Export {
	t.Helper()
	e, err := db.Export(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var file bytes.Buffer
	if err := e.Encode(&file); err != nil {
		t.Fatal(err)
	}
	if e, err = memory.DecodeExport(&file); err != nil {
		t.Fatal(err)
	}
	return e
}

func importInto(t *testing.T, db *DB, e memory.Export, dryRun bool) memory.ImportResult {
	t.Helper()
	result, err := db.Import(context.Background(), e, dryRun)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func checkResult(t *testing.T, got memory.ImportResult, added, known, superseded int) {
	t.Helper()
	if got.Added != added || got.Known != known || got.Superseded != superseded || len(got.Skipped) != 0 {
		t.Errorf("result = %+v, want %d added, %d known, %d superseded", got, added, known, superseded)
	}
}

// replacedBy returns the uid that superseded uid: "" if it is current, "erased"
// if the replacement is not there.
func replacedBy(t *testing.T, db *DB, uid string) string {
	t.Helper()
	var by string
	if err := db.db.QueryRow(`
		SELECT CASE WHEN m.superseded_by IS NULL THEN '' ELSE COALESCE(r.uid, 'erased') END
		FROM memories m LEFT JOIN memories r ON r.id = m.superseded_by
		WHERE m.uid = ?`, uid).Scan(&by); err != nil {
		t.Fatalf("%s: %v", uid, err)
	}
	return by
}

func newDB(t *testing.T) *DB {
	t.Helper()
	return openTest(t, filepath.Join(t.TempDir(), "t.db"))
}

// filled returns a database with a replaced entry, one replaced by a global
// entry, a global one and one whose replacement was erased.
func filled(t *testing.T) *DB {
	t.Helper()
	ctx := context.Background()
	db := newDB(t)
	p := resolve(t, db, pathAlias("/src/a"), originAlias("host:a"))
	m := newMemory(p, "p1", "port is 80")
	m.Agent, m.Session, m.Commit = "a", "s", "abc"
	m.Files = []memory.File{{Path: "x.go"}}
	old := addAt(t, db, m, 10)
	current := addAt(t, db, newMemory(p, "p2", "port is 8080"), 20)
	dup := addAt(t, db, newMemory(p, "p3", "use tabs"), 30)
	global := addAt(t, db, globalMemory("g1", "use tabs everywhere"), 5)
	gone := addAt(t, db, newMemory(p, "p4", "gone"), 40)
	orphan := addAt(t, db, newMemory(p, "p5", "replaced by gone"), 35)
	for old, by := range map[int64]int64{old: current, dup: global, orphan: gone} {
		if err := db.Supersede(ctx, p, old, by); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Delete(ctx, p, gone); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestImportRoundTrip(t *testing.T) {
	from, to := filled(t), newDB(t)
	e := exportOf(t, from)
	checkResult(t, importInto(t, to, e, false), 5, 0, 0)

	// A project with a portable origin is created with that alias alone.
	e.Projects[0].Aliases = []project.Alias{originAlias("host:a")}
	// Entries are now in order of age.
	got := exportOf(t, to)
	slices.SortFunc(e.Projects[0].Memories, func(a, b memory.ExportedMemory) int {
		return cmp.Compare(a.CreatedAt, b.CreatedAt)
	})
	if !reflect.DeepEqual(got, e) {
		t.Errorf("got  %+v\nwant %+v", got, e)
	}
	if by := replacedBy(t, to, "p5"); by != "erased" {
		t.Errorf("p5 replaced by %q", by)
	}

	checkResult(t, importInto(t, to, e, false), 0, 5, 0)
	checkResult(t, importInto(t, from, e, false), 0, 5, 0)
}

func TestImportDryRun(t *testing.T) {
	e, to := exportOf(t, filled(t)), newDB(t)
	checkResult(t, importInto(t, to, e, true), 5, 0, 0)
	if got := exportOf(t, to); len(got.Global)+len(got.Projects) != 0 {
		t.Errorf("saved %+v", got)
	}
	var projects int
	if err := to.db.QueryRow(`SELECT count(*) FROM projects`).Scan(&projects); err != nil || projects != 0 {
		t.Errorf("%d projects, %v", projects, err)
	}
}

func TestImportSupersedesForward(t *testing.T) {
	ctx := context.Background()
	from, to := newDB(t), newDB(t)
	p := resolve(t, from, pathAlias("/src/a"))
	old := addAt(t, from, newMemory(p, "p1", "port is 80"), 10)
	checkResult(t, importInto(t, to, exportOf(t, from), false), 1, 0, 0)
	before := exportOf(t, from)

	current := addAt(t, from, newMemory(p, "p2", "port is 8080"), 20)
	if err := from.Supersede(ctx, p, old, current); err != nil {
		t.Fatal(err)
	}
	checkResult(t, importInto(t, to, exportOf(t, from), false), 1, 1, 1)
	if by := replacedBy(t, to, "p1"); by != "p2" {
		t.Errorf("p1 replaced by %q", by)
	}
	// An older file does not make it current again.
	checkResult(t, importInto(t, to, before, false), 0, 1, 0)
	if by := replacedBy(t, to, "p1"); by != "p2" {
		t.Errorf("p1 replaced by %q after the old file", by)
	}
}

func TestImportOppositeSupersessions(t *testing.T) {
	ctx := context.Background()
	from, to := newDB(t), newDB(t)
	for i, db := range []*DB{from, to} {
		p := resolve(t, db, pathAlias("/src/a"))
		one := addAt(t, db, newMemory(p, "p1", "one"), 10)
		two := addAt(t, db, newMemory(p, "p2", "two"), 20)
		old, by := one, two
		if i == 1 {
			old, by = two, one
		}
		if err := db.Supersede(ctx, p, old, by); err != nil {
			t.Fatal(err)
		}
	}
	checkResult(t, importInto(t, to, exportOf(t, from), false), 0, 2, 0)
	if one, two := replacedBy(t, to, "p1"), replacedBy(t, to, "p2"); one != "" || two != "p1" {
		t.Errorf("p1 replaced by %q, p2 by %q", one, two)
	}
}

func TestImportSameText(t *testing.T) {
	ctx := context.Background()
	from, to := newDB(t), newDB(t)
	p := resolve(t, from, pathAlias("/src/a"))
	old := addAt(t, from, newMemory(p, "f1", "port is 80"), 20)
	current := addAt(t, from, newMemory(p, "f2", "port is 8080"), 30)
	if err := from.Supersede(ctx, p, current, old); err != nil {
		t.Fatal(err)
	}
	addAt(t, from, globalMemory("g1", "use tabs"), 5)
	q := resolve(t, to, pathAlias("/src/a"))
	addAt(t, to, newMemory(q, "t1", "port is 80"), 10)
	// The same text in a project is not the same as a global one.
	addAt(t, to, newMemory(q, "t2", "use tabs"), 10)

	e := exportOf(t, from)
	checkResult(t, importInto(t, to, e, false), 2, 1, 0)
	if by := replacedBy(t, to, "f2"); by != "t1" {
		t.Errorf("f2 replaced by %q, want the local t1", by)
	}
	checkResult(t, importInto(t, to, e, false), 0, 3, 0)
}

// A text that was replaced and then saved again must not form a cycle.
func TestImportSameTextAsReplaced(t *testing.T) {
	ctx := context.Background()
	from, to := newDB(t), newDB(t)
	p := resolve(t, from, pathAlias("/src/a"))
	first := addAt(t, from, newMemory(p, "p1", "port is 80"), 10)
	checkResult(t, importInto(t, to, exportOf(t, from), false), 1, 0, 0)
	second := addAt(t, from, newMemory(p, "p2", "port is 8080"), 20)
	if err := from.Supersede(ctx, p, first, second); err != nil {
		t.Fatal(err)
	}
	third := addAt(t, from, newMemory(p, "p3", "port is 80"), 30)
	if err := from.Supersede(ctx, p, second, third); err != nil {
		t.Fatal(err)
	}

	e := exportOf(t, from)
	checkResult(t, importInto(t, to, e, false), 2, 1, 1)
	for uid, want := range map[string]string{"p1": "p2", "p2": "p3", "p3": ""} {
		if by := replacedBy(t, to, uid); by != want {
			t.Errorf("%s replaced by %q, want %q", uid, by, want)
		}
	}
	checkResult(t, importInto(t, to, e, false), 0, 3, 0)
}

func TestImportBadLinks(t *testing.T) {
	entry := func(uid, by string) memory.ExportedMemory {
		return memory.ExportedMemory{
			UID: uid, Kind: memory.KindFact, Content: uid, CreatedAt: 1, Superseded: by != "", SupersededBy: by,
		}
	}
	db := newDB(t)
	checkResult(t, importInto(t, db, memory.Export{Projects: []memory.ExportedProject{
		{Aliases: []project.Alias{pathAlias("/a")}, Memories: []memory.ExportedMemory{
			entry("self", "self"), entry("one", "two"), entry("two", "one"), entry("cross", "other"),
		}},
		{Aliases: []project.Alias{pathAlias("/b")}, Memories: []memory.ExportedMemory{entry("other", "")}},
	}}, false), 5, 0, 0)
	for uid, want := range map[string]string{"self": "", "one": "two", "two": "", "cross": ""} {
		if by := replacedBy(t, db, uid); by != want {
			t.Errorf("%s replaced by %q, want %q", uid, by, want)
		}
	}
}

func TestImportSkipsUnclearProject(t *testing.T) {
	from, to := newDB(t), newDB(t)
	p := resolve(t, from, pathAlias("/src/a"))
	addAt(t, from, newMemory(p, "p1", "skipped"), 10)
	addAt(t, from, globalMemory("g1", "kept"), 10)
	resolve(t, to, pathAlias("/src/a"), originAlias("host:other"))

	got := importInto(t, to, exportOf(t, from), false)
	want := memory.ImportResult{Added: 1, Skipped: []memory.SkippedProject{{Name: "/src/a", Memories: 1}}}
	if !reflect.DeepEqual(got, want) || count(t, to) != 1 {
		t.Errorf("result = %+v, %d entries", got, count(t, to))
	}
}

func TestImportFullDatabase(t *testing.T) {
	from := newDB(t)
	p := resolve(t, from, pathAlias("/src/a"))
	for i := range 200 {
		addAt(t, from, newMemory(p, fmt.Sprint("p", i), fmt.Sprint(i, strings.Repeat("x", 500))), 10)
	}
	e := exportOf(t, from)
	to, err := open(context.Background(), filepath.Join(t.TempDir(), "t.db"), 20*pageSize)
	if err != nil {
		t.Fatal(err)
	}
	defer to.Close()

	_, err = to.Import(context.Background(), e, false)
	if err == nil || !strings.Contains(err.Error(), "database is full") {
		t.Fatalf("err = %v", err)
	}
	var projects int
	if err := to.db.QueryRow(`SELECT count(*) FROM projects`).Scan(&projects); err != nil {
		t.Fatal(err)
	}
	if projects != 0 || count(t, to) != 0 {
		t.Errorf("%d projects and %d entries left", projects, count(t, to))
	}
}
