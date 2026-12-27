# Tasks: `inktrace project link`
Status: not started

- [ ] 1. Normalize a path that no longer exists
  - edit: `internal/project/project.go`, `internal/project/project_test.go` | read: `internal/project/project.go:91-97`
  - contract: `MovedPath(path string) (string, error)` — absolute; resolves symlinks in the deepest existing parent; errors if path exists
  - done: `go test ./internal/project -run TestMovedPath`
- [ ] 2. Link projects in the store
  - edit: `internal/store/projects.go`, `internal/store/store_test.go` | read: `internal/store/projects.go:37-121`, `internal/store/store_test.go:709-753`
  - contract: `(d *DB) LinkProject(ctx context.Context, oldPath string, aliases []project.Alias, merge bool) (moved int, err error)`
  - find the old project by path `oldPath`, or git-dir `oldPath` or `oldPath/.git`; unknown is an error
  - every failure leaves the database unchanged; an error for existing memories gives the count and names `--merge`
  - order: check origins, move memories, repoint aliases, drop old ones, delete the emptied project
  - tests: unused folder, empty project, refusal, merge, origin conflict, `/a` not matching `/ab`, third project untouched
  - done: `go test ./internal/store -run TestLinkProject`

--- session cut: store -> workspace and CLI ---

- [ ] 3. Expose it in the workspace, without registering the new folder first
  - edit: `internal/workspace/workspace.go`, `internal/workspace/workspace_test.go` | read: `internal/workspace/workspace.go:38-86`
  - contract: `LinkProject(ctx context.Context, dir, oldPath string, merge bool) (int, error)` — uses `openDatabase`, not `Open`
  - test: rename a real git repo without a remote, link it, then recall and digest show the old memory
  - done: `go test ./internal/workspace -run TestLinkProject`
- [ ] 4. Add the command
  - edit: `internal/cli/cli.go`, `internal/cli/cli_test.go` | read: `internal/cli/cli.go:18-145`, `internal/cli/cli_test.go:185-271`
  - contract: prints `linked to the project of OLD_PATH`, plus `, moved N memories` after a merge; bad arguments exit 2, refusals exit 1
  - done: `go test ./internal/cli -run 'TestProjectLink|TestErrors'`

## Fresh session
- [ ] 5. Update the docs from `git diff`
  - edit: `docs/architecture.md`, `docs/decisions/0003-budgeted-curated-memory.md`, `AGENTS.md` | read: `docs/architecture.md:98-103`, ADR 0003 `:115-145`
  - remove `project link` from "Planned"; record `--merge` as the one explicit exception to "never merges"
  - done: `make verify`
