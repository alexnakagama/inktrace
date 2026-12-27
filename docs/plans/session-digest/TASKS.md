# Tasks: session-start digest
Status: not started

- [ ] 1. Test hooks in both agents with a throwaway script (no source changes)
  - check: stdout reaches the model, which folder the hook runs in, and whether it can write under `~/.local/share` (remove the probe file afterwards)
  - done: one `claude -p --settings <file>` run and one `codex exec` run each repeat a random word printed by the hook
- [ ] 2. Add a query for recent memories
  - edit: `internal/store/store.go`, `internal/store/store_test.go` | read: `internal/store/store.go:290-347`
  - contract: `(*DB) Recent(ctx context.Context, projectID int64, kinds []string, limit int) ([]memory.Memory, error)`; current memories only, highest id first, empty `kinds` means all; share row scanning with `match`
  - done: `go test ./internal/store -run TestRecent`
- [ ] 3. Look up a project without creating it
  - edit: `internal/store/projects.go`, `internal/store/store_test.go` | read: `internal/store/projects.go:12-91`
  - contract: `(*DB) FindProject(ctx context.Context, aliases []project.Alias) (int64, error)`; returns 0 if unknown, writes nothing, reports the same conflicts as `ResolveProject`
  - done: `go test ./internal/store -run TestFindProject`
- [ ] 4. Build the digest in the core (after: 2)
  - edit: `internal/memory/memory.go`, `internal/memory/memory_test.go` | read: `internal/memory/memory.go:16-41,73-82,243-297`, `internal/memory/memory_test.go:12-56,200-235`
  - contract: `MaxDigestChars = 2000`; add `Recent` to `Store`; `(*Service) Digest(ctx context.Context, projectID int64) (string, error)`; the limit includes the header, no entry appears twice, other projects' entries are dropped
  - done: `go test ./internal/memory -run TestDigest`

--- session cut: core -> CLI ---

- [ ] 5. Add the `digest` command (after: 3, 4)
  - edit: `internal/workspace/workspace.go`, `internal/cli/cli.go`, `internal/cli/cli_test.go` | read: `internal/workspace/workspace.go:23-54`, `internal/cli/cli.go:18-151`
  - contract: `workspace.Digest(ctx context.Context, dir string) (string, error)`, empty for an unknown project; `inktrace digest` takes no arguments (exit 2 otherwise) and is listed in the usage text
  - tests: no cross-project leak, superseded entries hidden, unknown folder prints nothing and adds no project
  - done: `go test ./internal/cli ./internal/workspace`
- [ ] 6. Try the real command as a hook in both agents (after: 5)
  - use a temporary `INKTRACE_DB`; also test the default folder from Codex, following the result of task 1
  - done: each agent, with no inktrace MCP server, states a memory saved beforehand

## Fresh session
- [ ] 7. Update the docs
  - edit: `AGENTS.md` (status, hook setup for each agent, Codex trust step), `docs/architecture.md` (today, planned, tested versions), ADR 0003 (move the hook check out of "Unverified")
  - done: `make verify` passes and `grep -rn digest AGENTS.md docs/architecture.md` shows no outdated "planned" label
