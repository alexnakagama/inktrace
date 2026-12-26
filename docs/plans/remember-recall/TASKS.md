# Tasks: remember and recall (step 1)
Status: not started

- [ ] 1. Define the core types and rules
  - edit: `internal/memory/memory.go`, `internal/memory/memory_test.go` (new) | read: `docs/architecture.md:36-47`
  - contract: `type Store interface { Add(ctx, Memory) (int64, error); Search(ctx, projectID int64, query string, limit int) ([]Memory, error) }`
  - contract: `Service.Remember(ctx, Memory) (int64, error)` — empty, over 600 characters or bad kind fails
  - contract: `Service.Recall(ctx, projectID int64, query string) (string, error)` — at most 3,000 characters
  - done: `go test ./internal/memory`
- [ ] 2. Store and search memories in SQLite
  - edit: `internal/store/store.go`, `internal/store/schema.sql`, `internal/store/store_test.go` (new) | read: `docs/decisions/0003-budgeted-curated-memory.md:105-113`
  - contract: `Open(ctx, path string) (*DB, error)`; `*DB` implements `memory.Store`; 100 MB cap
  - done: `go test ./internal/store` — includes several processes writing at once

--- session cut: storage -> project and CLI ---

- [ ] 3. Recognize the current project
  - edit: `internal/project/project.go`, `internal/project/project_test.go`, `internal/store/projects.go` (new) | read: `docs/decisions/0003-budgeted-curated-memory.md:115-137`
  - contract: `Detect(ctx, dir string) ([]Alias, error)` — worktrees match; credentials removed from remote URLs
  - contract: `(*DB).ResolveProject(ctx, []Alias) (int64, error)` — conflicting aliases fail
  - done: `go test ./internal/project`
- [ ] 4. Add the `remember` and `recall` commands
  - edit: `internal/cli/cli.go`, `internal/cli/cli_test.go` (new), `cmd/inktrace/main.go`
  - contract: `Run(ctx, args []string, stdout, stderr io.Writer) int` — two projects never see each other's memories
  - done: `go test ./internal/cli`

## Fresh session
- [ ] 5. Update `AGENTS.md` and `docs/architecture.md` to match what was built, with Codex marked untested
  - done: `make verify`
