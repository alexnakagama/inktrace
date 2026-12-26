package store

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alexnakagama/inktrace/internal/memory"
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
	id, err := memory.NewService(db).Remember(context.Background(), memory.Memory{ProjectID: project, Content: content})
	if err != nil {
		t.Fatal(err)
	}
	return id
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
		Files: []string{"x.go"},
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
	if m.ProjectID != mine || m.Agent != "a" || m.Commit != "c" || len(m.Files) != 1 {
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
		_, err := s.Remember(context.Background(), memory.Memory{ProjectID: p, Content: strings.Repeat("word ", 100)})
		if err != nil {
			if !strings.Contains(err.Error(), "database is full") {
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
