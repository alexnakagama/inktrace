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
	// dir is where the commit of a saved memory is read.
	dir string
	// agent and session name who is saving; see SetSource.
	agent, session string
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
	return &Workspace{db: db, service: newService(db, aliases, dir), project: id, dir: dir}, nil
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
	return newService(db, aliases, dir).WithUsageLog().Digest(ctx, id)
}

// Status says whether the database opens and which project a directory is in.
type Status struct {
	Database    string // the path of the file
	DatabaseErr error
	Project     string // the folder of the project
	Known       bool   // something is saved for it
	ProjectErr  error
}

// Check opens the database and detects the project of dir. Like Digest, it
// does not record an unknown project.
func Check(ctx context.Context, dir string) Status {
	var s Status
	var db *store.DB
	s.Database, s.DatabaseErr = databasePath()
	if s.DatabaseErr == nil {
		if db, s.DatabaseErr = store.Open(ctx, s.Database); s.DatabaseErr == nil {
			defer db.Close()
		}
	}

	aliases, err := project.Detect(ctx, dir)
	if err != nil {
		s.Project, s.ProjectErr = dir, err
		return s
	}
	if s.Project = project.Root(aliases); s.Project == "" {
		s.Project = dir
	}
	if s.DatabaseErr == nil {
		var id int64
		id, s.ProjectErr = db.FindProject(ctx, aliases)
		s.Known = id != 0
	}
	return s
}

// List lists the memories of the project of dir; see memory.Service.List. Like
// Digest, it does not record an unknown project.
func List(ctx context.Context, dir, kind string, onlyStale bool) (string, error) {
	db, aliases, err := openDatabase(ctx, dir)
	if err != nil {
		return "", err
	}
	defer db.Close()

	id, err := db.FindProject(ctx, aliases)
	if err != nil {
		return "", err
	}
	return newService(db, aliases, dir).List(ctx, id, kind, onlyStale)
}

// Usage summarizes the logged digest and recall sizes; see
// memory.Service.Usage. Like Prune, it needs no project.
func Usage(ctx context.Context) (string, error) {
	db, err := openStore(ctx)
	if err != nil {
		return "", err
	}
	defer db.Close()
	return memory.NewService(db).Usage(ctx)
}

// Projects lists every project that has memories; see memory.Service.Projects.
// Like Prune, it needs no project.
func Projects(ctx context.Context) (string, error) {
	db, err := openStore(ctx)
	if err != nil {
		return "", err
	}
	defer db.Close()
	return memory.NewService(db).Projects(ctx)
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

// Export writes the memories of every project and the global ones to a new file
// at path, readable by the user only, and returns how many. It never overwrites
// a file, and creates none if there are no memories. Like Prune, it needs no
// project.
func Export(ctx context.Context, path string) (int, error) {
	db, err := openStore(ctx)
	if err != nil {
		return 0, err
	}
	defer db.Close()

	e, err := memory.NewService(db).Export(ctx)
	if err != nil {
		return 0, err
	}
	n := len(e.Global)
	for _, p := range e.Projects {
		n += len(p.Memories)
	}
	if n == 0 {
		return 0, nil
	}
	if err := writeExport(path, e); err != nil {
		return 0, err
	}
	return n, nil
}

// writeExport creates the file at path, and removes it if it cannot be written
// in full.
func writeExport(path string, e memory.Export) (err error) {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("create export file: %w", err)
	}
	defer func() {
		if closeErr := f.Close(); err == nil && closeErr != nil {
			err = fmt.Errorf("write export file: %w", closeErr)
		}
		if err != nil {
			os.Remove(path)
		}
	}()
	return e.Encode(f)
}

// Import merges the export file at path into the database; see
// store.DB.Import. A file that does not pass memory.DecodeExport is rejected
// before the database is opened. Like Prune, it needs no project.
func Import(ctx context.Context, path string, dryRun bool) (memory.ImportResult, error) {
	e, err := readExport(path)
	if err != nil {
		return memory.ImportResult{}, err
	}
	db, err := openStore(ctx)
	if err != nil {
		return memory.ImportResult{}, err
	}
	defer db.Close()
	return memory.NewService(db).Import(ctx, e, dryRun)
}

func readExport(path string) (memory.Export, error) {
	f, err := os.Open(path)
	if err != nil {
		return memory.Export{}, fmt.Errorf("open export file: %w", err)
	}
	defer f.Close()
	return memory.DecodeExport(f)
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

// ForgetProject erases the project called name, or with dryRun only reports it;
// see store.DB.ForgetProject. name may also be a folder, relative or through a
// symlink, that need not exist any more. Like Prune, it needs no project.
func ForgetProject(ctx context.Context, name string, dryRun bool) (store.ForgottenProject, error) {
	// An empty name would resolve to the current folder. A name that is no
	// path, such as an origin, may fail to resolve and still match as it is.
	path := ""
	if name != "" {
		if resolved, err := project.RecordedPath(name); err == nil {
			path = resolved
		}
	}
	db, err := openStore(ctx)
	if err != nil {
		return store.ForgottenProject{}, err
	}
	defer db.Close()
	return db.ForgetProject(ctx, name, path, dryRun)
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

// SetSource names the agent and the session that the next memories are saved by.
// Either may be empty.
func (w *Workspace) SetSource(agent, session string) {
	w.agent, w.session = agent, session
}

// LogUsage records the size of this Workspace's later recalls; see Usage.
func (w *Workspace) LogUsage() {
	w.service = w.service.WithUsageLog()
}

// Remember saves a memory of the project, or a global one; see
// memory.Service.Remember. files are the paths of the files it is about, relative
// to the directory the Workspace was opened in. A project memory also records
// the commit checked out there.
func (w *Workspace) Remember(ctx context.Context, kind, text string, global bool, supersedes int64, files []string) (memory.Saved, error) {
	m := memory.Memory{ProjectID: w.project, Kind: kind, Content: text, Agent: w.agent, Session: w.session}
	if global {
		m.Scope = memory.ScopeGlobal
	} else {
		m.Commit = project.Head(ctx, w.dir)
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

// Confirm clears the stale mark of one memory of the project; see
// memory.Service.Confirm.
func (w *Workspace) Confirm(ctx context.Context, id int64) error {
	return w.service.Confirm(ctx, w.project, id)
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
