# Tasks: global memories
Status: not started

- [ ] 1. Make the store read and write global memories
  - edit: `internal/memory/memory.go` (add `ScopeGlobal = "global"`), `internal/store/store.go`, `internal/store/store_test.go` | read: `internal/store/store.go:150-385`
  - contract: `insert` writes a NULL `project_id` for global scope; reads return `ProjectID` 0
  - contract: `FindSame`, `Delete`, `match` and `Recent` accept `(project_id = ? OR project_id IS NULL)`; project id 0 means global only
  - contract: `supersede` accepts a global `oldID` only if `newID` is global; otherwise `memory.ErrNotFound`
  - done: `go test ./internal/store`
- [ ] 2. Apply the scope rules in the core
  - edit: `internal/memory/memory.go`, `internal/memory/memory_test.go` | read: `internal/memory/memory.go:78-98,139-353`
  - contract: `Remember` takes `m.Scope` (empty means project, unknown is an error); `m.ProjectID` is still required, as the project it is saved from
  - contract: a global save calls `FindSame` with project 0; a failed project save over a global id explains the rule
  - contract: one `visible(m Memory, projectID int64) bool` replaces the filters in `similar`, `Recall` and `Digest`
  - contract: `fullEntry` and `titleEntry` print `[kind, global]` for global entries
  - contract: `Digest(ctx, 0)` returns global entries only, a negative id fails; global entries after the 6th go last; the header mentions global notes
  - done: `go test ./internal/memory`

--- session cut: core -> interfaces ---

- [ ] 3. Expose it in the workspace, CLI and MCP (one task: the signature change breaks both callers)
  - edit: `internal/workspace/workspace.go`, `internal/cli/cli.go`, `internal/mcp/mcp.go`, and their tests | read: `internal/workspace/workspace.go:38-75`, `internal/cli/cli.go:18-66,111-145`, `internal/mcp/mcp.go:12-47`
  - contract: `(*Workspace).Remember(ctx context.Context, kind, text string, global bool, supersedes int64) (memory.Saved, error)`
  - contract: `workspace.Digest` calls the core with id 0 for an unknown project
  - contract: `--global` is valid only on `remember`; MCP `rememberInput` gains `global`
  - tests: save globally in one folder, then recall, digest and forget it from another; `projects` stays empty after a digest
  - done: `go test ./internal/workspace ./internal/cli ./internal/mcp`

## Fresh session
- [ ] 4. Update the docs from `git diff` and `PLAN.md`, then run the full check
  - edit: `AGENTS.md`, `docs/architecture.md`, `docs/decisions/0003-budgeted-curated-memory.md`
  - contract: records the supersede, forget and digest rules, and removes global memories from "planned"
  - done: `make verify`
