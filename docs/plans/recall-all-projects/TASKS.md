# Tasks: Recall across all projects
Status: not started

- [ ] 1. Add the store queries
  - edit: `internal/store/store.go`, `internal/store/store_test.go`, `internal/memory/memory.go` (new field only) | read: `internal/store/store.go:429-548`, `internal/store/schema.sql:8-14`
  - contract: `Memory.Project string`, set only by the two methods below; empty for global entries, `project N` if the project has no alias
  - contract: `(*DB) SearchAll(ctx, query string, limit int) ([]memory.Memory, error)` and `(*DB) GetAny(ctx, id int64) (memory.Memory, error)`; superseded entries excluded, a missing id gives `memory.ErrNotFound`
  - done: `go test ./internal/store -run 'TestSearchAll|TestGetAny|TestGlobal|TestGet'`
- [ ] 2. Add the core methods (after: 1)
  - edit: `internal/memory/memory.go`, `internal/memory/memory_test.go` | read: `internal/memory/memory.go:89-122,373-463,523-548`, `internal/memory/memory_test.go:93-105,358-393`
  - contract: `SearchAll` and `GetAny` join the `Store` interface and `fakeStore`
  - contract: `(*Service) RecallAll(ctx, query string) (string, error)` and `RecallAllID(ctx, id int64) (string, error)` share formatting with `Recall` and `RecallID`; `label` adds the cleaned project name
  - tests: budget with a very long path, a path containing a line break, `Recall` still hiding other projects
  - done: `go test ./internal/memory -run TestRecall`

--- session cut: core -> CLI ---

- [ ] 3. Wire the command (after: 2)
  - edit: `internal/workspace/workspace.go`, `internal/cli/cli.go`, `internal/cli/cli_test.go` | read: `internal/workspace/workspace.go:55-66`, `internal/cli/cli.go:18-39,76-149,160-171`, `internal/cli/cli_test.go:31-52,295-350`
  - contract: `workspace.RecallAll(ctx, query string) (string, error)` and `workspace.RecallAllID(ctx, id int64) (string, error)`, opened like `workspace.Prune`
  - contract: `--all-projects` accepted by `recall` only, before the words; no match prints `no memories found` to stderr and exits 0; `usage` says stale marks are not shown
  - done: `go test ./internal/cli -run 'TestAllProjects|TestProjectsStaySeparate|TestErrors'`

## Fresh session
- [ ] 4. Update the docs from `git diff` + `PLAN.md`
  - edit: `AGENTS.md`, `docs/architecture.md` (remove the "Planned" section), `docs/decisions/0003-budgeted-curated-memory.md` (amend: CLI only, no stale mark)
  - done: `make verify`; docs record shipped behavior and deviations from `PLAN.md`
