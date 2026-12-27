# Tasks: List projects
Status: not started

- [ ] 1. Add the type and the store query
  - edit: `internal/memory/memory.go`, `internal/store/store.go`, `internal/store/store_test.go` | read: `internal/store/store.go:630-664`, `internal/store/store_test.go:22-55`, `internal/store/store_test.go:1250-1312`
  - contract: `type ProjectCount struct { Name string; Count int; Latest time.Time }` in `memory`; `Name` is `""` for global
  - contract: `func (d *DB) Projects(ctx context.Context) ([]memory.ProjectCount, error)` — groups current memories by `project_id`; order as in `PLAN.md`
  - contract: move the name subquery of `queryAny` into a shared const; `queryAny` behaves as before
  - test: latest path wins, git-dir and `project ID` fallbacks, superseded not counted, empty project left out, global last
  - done: `go test ./internal/store -run 'TestProjects|TestSearchAll|TestGetAny'`
- [ ] 2. Add the service method that formats the list
  - edit: `internal/memory/memory.go`, `internal/memory/memory_test.go` | read: `internal/memory/memory.go:139-160`, `internal/memory/memory.go:805-838`, `internal/memory/memory_test.go:48-161`
  - contract: `Store` gains `Projects(ctx context.Context) ([]ProjectCount, error)`; `fakeStore` implements it
  - contract: `func (s *Service) Projects(ctx context.Context) (string, error)` — `""` when empty; errors wrapped as `projects: %w`
  - test: singular and plural, path over 80 characters kept whole, newline and ESC quoted, empty, store error
  - done: `go test ./internal/memory -run TestProjects`

--- session cut: core -> cli ---

- [ ] 3. Wire the command
  - edit: `internal/workspace/workspace.go`, `internal/cli/cli.go`, `internal/cli/cli_test.go` | read: `internal/workspace/workspace.go:112-146`, `internal/cli/cli.go:21-56`, `internal/cli/cli.go:124-150`, `internal/cli/cli.go:194-210`, `internal/cli/cli.go:423-436`, `internal/cli/cli.go:548-556`, `internal/cli/cli_test.go:63-105`, `internal/cli/cli_test.go:538-560`
  - contract: `func Projects(ctx context.Context) (string, error)` in `workspace`, same shape as `Usage`
  - contract: `projects` joins the no-flags case and the no-arguments group, prints through `writeFound`, and gets a line in `usage` after `project link`
  - test: run from the folder with a broken `.git`, as `TestAllProjects` does; empty database; `{"projects", "extra"}` is `exitUsage` in `TestErrors`
  - done: `go test ./internal/cli -run 'TestProjects|TestErrors'`

## Fresh session
- [ ] 4. Update the docs
  - edit: `README.md`, `AGENTS.md`, `docs/architecture.md` | read: `README.md:146-186`, `AGENTS.md:9-45`, `docs/architecture.md:25-44`, `docs/architecture.md:112-130`
  - contract: README names it next to `project link` as the way to find `OLD_PATH`; architecture lists it in the `internal/cli` row, the "every command except" list, and its own data-flow bullet
  - done: `grep -n 'inktrace projects' README.md AGENTS.md docs/architecture.md`
- [ ] 5. Run the full check and archive the plan as `docs/plans/archive/projects.md`, in the form of `docs/plans/archive/setup-remove.md` (after: 4)
  - done: `make verify`
