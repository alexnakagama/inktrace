package store

import (
	"bytes"
	"context"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/alexnakagama/inktrace/internal/memory"
	"github.com/alexnakagama/inktrace/internal/project"
)

// addAt saves m as of the given Unix time and returns its id.
func addAt(t *testing.T, db *DB, m memory.Memory, created int64) int64 {
	t.Helper()
	m.CreatedAt = time.Unix(created, 0)
	id, err := db.Add(context.Background(), m)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func globalMemory(uid, content string) memory.Memory {
	return memory.Memory{UID: uid, Scope: memory.ScopeGlobal, Kind: memory.KindFact, Content: content}
}

func resolve(t *testing.T, db *DB, aliases ...project.Alias) int64 {
	t.Helper()
	id, err := db.ResolveProject(context.Background(), aliases)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestExport(t *testing.T) {
	ctx := context.Background()
	db := openTest(t, filepath.Join(t.TempDir(), "t.db"))
	path := project.Alias{Kind: project.KindPath, Value: "/src/a"}
	origin := project.Alias{Kind: project.KindOrigin, Value: "host:a"}
	p := resolve(t, db, path, origin)
	resolve(t, db, project.Alias{Kind: project.KindPath, Value: "/src/empty"})

	m := newMemory(p, "p1", "port is 80")
	m.Agent, m.Session, m.Commit = "a", "s", "abc"
	m.Files = []memory.File{{Path: "x.go", Hash: "h"}}
	old := addAt(t, db, m, 10)
	current := addAt(t, db, newMemory(p, "p2", "port is 8080"), 20)
	if err := db.Supersede(ctx, p, old, current); err != nil {
		t.Fatal(err)
	}
	at := supersededAt(t, db, old)
	orphan := addAt(t, db, globalMemory("g1", "old rule"), 5)
	erased := addAt(t, db, globalMemory("g2", "new rule"), 6)
	if _, err := db.db.Exec(`UPDATE memories SET superseded_by = ? WHERE id = ?`, erased, orphan); err != nil {
		t.Fatal(err)
	}
	if err := db.Delete(ctx, p, erased); err != nil {
		t.Fatal(err)
	}

	got, err := db.Export(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := memory.Export{
		Format:  memory.ExportFormat,
		Version: memory.ExportVersion,
		Global: []memory.ExportedMemory{
			{UID: "g1", Kind: memory.KindFact, Content: "old rule", CreatedAt: 5, Superseded: true},
		},
		Projects: []memory.ExportedProject{{
			Aliases: []project.Alias{path, origin},
			Memories: []memory.ExportedMemory{
				{
					UID: "p1", Kind: memory.KindFact, Content: "port is 80", Agent: "a", Session: "s", Commit: "abc",
					Files: []memory.File{{Path: "x.go", Hash: "h"}}, CreatedAt: 10,
					Superseded: true, SupersededBy: "p2", SupersededAt: at,
				},
				{UID: "p2", Kind: memory.KindFact, Content: "port is 8080", CreatedAt: 20},
			},
		}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

func TestExportEmpty(t *testing.T) {
	db := openTest(t, filepath.Join(t.TempDir(), "t.db"))
	got, err := db.Export(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := got.Encode(&out); err != nil {
		t.Fatal(err)
	}
	if _, err := memory.DecodeExport(&out); err != nil || len(got.Global)+len(got.Projects) != 0 {
		t.Errorf("got %+v, %v", got, err)
	}
}
