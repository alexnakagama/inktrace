# Tasks: project forget
Status: not started

- [ ] 1. Resolve a path whether or not it still exists
  - edit: `internal/project/project.go`, `internal/project/project_test.go` | read: `internal/project/project.go:104-150`, `internal/project/project_test.go:189-218`
  - contract: `RecordedPath(path string) (string, error)` — `resolve` if it exists, else the parent walk of `MovedPath`; share that walk, `MovedPath` unchanged
  - done: `go test ./internal/project -run 'TestRecordedPath|TestMovedPath'`
- [ ] 2. Erase a project in the store
  - edit: `internal/store/store.go`, `internal/store/projects.go`, `internal/store/store_test.go` | read: `internal/store/store.go:396-493`, `internal/store/projects.go:73-109`, `internal/store/store_test.go:532-617`, `internal/store/store_test.go:713-750`
  - contract: `type ForgottenProject struct { Memories, Superseded int; Aliases []project.Alias }`
  - contract: `(d *DB) ForgetProject(ctx context.Context, name, path string, dryRun bool) (ForgottenProject, error)` — `name` matches any alias value or `project N` (only without aliases); `path` matches path, git-dir and `path/.git`
  - contract: delete order memories, project_aliases, projects; split the secure-delete and checkpoint steps out of `erase` for reuse; wrap errors with `fullError`
  - test: other project and global entries survive; dry run changes nothing; unknown and ambiguous names fail; text gone from db and WAL; works at the disk cap; a later `Add` with the old id fails
  - done: `go test ./internal/store -run 'TestForgetProject|TestDelete|TestPurge'`
- [ ] 3. Expose it in workspace (after: 1, 2)
  - edit: `internal/workspace/workspace.go`, `internal/workspace/workspace_test.go` | read: `internal/workspace/workspace.go:123-146`, `internal/workspace/workspace.go:239-254`, `internal/workspace/workspace_test.go:160-185`
  - contract: `ForgetProject(ctx context.Context, name string, dryRun bool) (store.ForgottenProject, error)` — uses `openStore`; detects and records no project
  - test: by path with the folder present, deleted, and through a symlink; run from an unrelated folder
  - done: `go test ./internal/workspace -run TestForgetProject`

--- session cut: core -> cli ---

- [ ] 4. Add `project forget` to the CLI (after: 3)
  - edit: `internal/cli/cli.go`, `internal/cli/cli_test.go` | read: `internal/cli/cli.go:21-57`, `internal/cli/cli.go:85-235`, `internal/cli/cli.go:450-466`, `internal/cli/cli_test.go:508-600`
  - contract: `forgetProject(ctx context.Context, name string, yes bool, stdout, stderr io.Writer) error`; `--yes` only on `project forget`, `--merge` only on `project link`
  - contract: stdout `would erase 12 memories and 3 superseded entries of:` (`erased ...` with `--yes`), then one alias per line, indented and `%q`-quoted
  - test: exit 1 and memories intact without `--yes`; gone from `projects` with it; bare `project`, no name, two names and `--yes` after the name are usage errors
  - done: `go test ./internal/cli -run 'TestProjectForget|TestProjectLink|TestErrors'`

## Fresh session
- [ ] 5. Document it from `git diff` and `PLAN.md`
  - edit: `README.md`, `AGENTS.md`, `docs/architecture.md` | read: `README.md:192-245`, `AGENTS.md:30-45`, `docs/architecture.md:38-106`
  - contract: covers `--yes`, all clones losing the memories, restarting running agents, and re-import; adds the command to the list of those that detect no project
  - done: `grep -n "project forget" README.md AGENTS.md docs/architecture.md && make verify`
