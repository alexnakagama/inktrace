// Package workspace opens the memories of the project in one directory, so
// that every interface sets up the core the same way.
package workspace

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/alexnakagama/inktrace/internal/memory"
	"github.com/alexnakagama/inktrace/internal/project"
	"github.com/alexnakagama/inktrace/internal/store"
)

// Workspace is the open database, bound to one project.
type Workspace struct {
	db      *store.DB
	service *memory.Service
	project int64
}

// Open opens the database named by INKTRACE_DB, or the default one, for the
// project of dir. The caller must Close the Workspace.
func Open(ctx context.Context, dir string) (*Workspace, error) {
	db, aliases, err := openDatabase(ctx, dir)
	if err != nil {
		return nil, err
	}
	id, err := db.ResolveProject(ctx, aliases)
	if err != nil {
		db.Close()
		return nil, err
	}
	return &Workspace{db: db, service: newService(db, aliases, dir), project: id}, nil
}

// Digest returns the digest of the project of dir; see memory.Service.Digest.
// An unknown project gets the global entries only, and is not recorded: a
// session-start hook runs in every folder that gets opened.
func Digest(ctx context.Context, dir string) (string, error) {
	db, aliases, err := openDatabase(ctx, dir)
	if err != nil {
		return "", err
	}
	defer db.Close()

	id, err := db.FindProject(ctx, aliases)
	if err != nil {
		return "", err
	}
	return newService(db, aliases, dir).Digest(ctx, id)
}

// Prune erases the superseded entries of every project, or only counts them on
// a dry run; see memory.Service.Prune. It needs no project, so it works from any
// directory.
func Prune(ctx context.Context, dryRun bool) (int, error) {
	db, err := openStore(ctx)
	if err != nil {
		return 0, err
	}
	defer db.Close()
	return memory.NewService(db).Prune(ctx, dryRun)
}

// RecallAll searches the memories of every project; see
// memory.Service.RecallAll. Like Prune, it needs no project.
func RecallAll(ctx context.Context, query string) (string, error) {
	db, err := openStore(ctx)
	if err != nil {
		return "", err
	}
	defer db.Close()
	return memory.NewService(db).RecallAll(ctx, query)
}

// RecallAllID returns one memory of any project in full; see
// memory.Service.RecallAllID.
func RecallAllID(ctx context.Context, id int64) (string, error) {
	db, err := openStore(ctx)
	if err != nil {
		return "", err
	}
	defer db.Close()
	return memory.NewService(db).RecallAllID(ctx, id)
}

// LinkProject gives the project of dir the memories saved at oldPath, where its
// folder was before being moved; see store.DB.LinkProject. It must not record
// dir first, so it does not use Open.
func LinkProject(ctx context.Context, dir, oldPath string, merge bool) (int, error) {
	oldPath, err := project.MovedPath(oldPath)
	if err != nil {
		return 0, err
	}
	db, aliases, err := openDatabase(ctx, dir)
	if err != nil {
		return 0, err
	}
	defer db.Close()
	return db.LinkProject(ctx, oldPath, aliases, merge)
}

// newService returns the core for the project of dir, which names files
// relative to it.
func newService(db *store.DB, aliases []project.Alias, dir string) *memory.Service {
	return memory.NewService(db).WithFiles(project.Root(aliases), dir)
}

// openDatabase returns the open database and the aliases of dir's project.
func openDatabase(ctx context.Context, dir string) (*store.DB, []project.Alias, error) {
	aliases, err := project.Detect(ctx, dir)
	if err != nil {
		return nil, nil, err
	}
	db, err := openStore(ctx)
	if err != nil {
		return nil, nil, err
	}
	return db, aliases, nil
}

func openStore(ctx context.Context) (*store.DB, error) {
	path, err := databasePath()
	if err != nil {
		return nil, err
	}
	return store.Open(ctx, path)
}

// Remember saves a memory of the project, or a global one; see
// memory.Service.Remember. files are the paths of the files it is about, relative
// to the directory the Workspace was opened in.
func (w *Workspace) Remember(ctx context.Context, kind, text string, global bool, supersedes int64, files []string) (memory.Saved, error) {
	m := memory.Memory{ProjectID: w.project, Kind: kind, Content: text}
	if global {
		m.Scope = memory.ScopeGlobal
	}
	for _, f := range files {
		m.Files = append(m.Files, memory.File{Path: f})
	}
	return w.service.Remember(ctx, m, supersedes)
}

// Recall searches the project's and the global memories; see memory.Service.Recall.
func (w *Workspace) Recall(ctx context.Context, query string) (string, error) {
	return w.service.Recall(ctx, w.project, query)
}

// RecallID returns one memory of the project, or a global one, in full; see
// memory.Service.RecallID.
func (w *Workspace) RecallID(ctx context.Context, id int64) (string, error) {
	return w.service.RecallID(ctx, w.project, id)
}

// Forget erases one memory of the project, or a global one.
func (w *Workspace) Forget(ctx context.Context, id int64) error {
	return w.service.Forget(ctx, w.project, id)
}

// Close closes the database.
func (w *Workspace) Close() error {
	return w.db.Close()
}

func databasePath() (string, error) {
	if path := os.Getenv("INKTRACE_DB"); path != "" {
		return path, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("find the database; set INKTRACE_DB: %w", err)
	}
	return filepath.Join(home, ".local", "share", "inktrace", "inktrace.db"), nil
}
