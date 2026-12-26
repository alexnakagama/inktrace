# Tasks: MCP server
Status: not started

- [ ] 1. Test how both agents run an MCP server
  - edit: scratchpad only (throwaway Go server and log)
  - contract: log pid, starting folder, `PWD`, names of `*_DIR` variables, and whether a write under `~/.local/share/inktrace-probe/` works; remove that folder afterwards
  - run: `codex exec` and `claude -p`, each with two sessions at once in two different git repos
  - done: log shows the right folder and a successful write for all four sessions; otherwise stop and ask
- [ ] 2. Move the shared setup out of the CLI
  - edit: `internal/workspace/workspace.go` (new), `internal/workspace/workspace_test.go` (new), `internal/cli/cli.go` | read: `internal/cli/cli.go:106-181`, `internal/cli/cli_test.go:11-29`
  - contract: `Open(ctx context.Context, dir string) (*Workspace, error)`; methods `Remember(ctx, kind, text string, supersedes int64) (memory.Saved, error)`, `Recall(ctx, query string) (string, error)`, `Forget(ctx, id int64) error`, `Close() error`
  - done: `go test ./internal/workspace ./internal/cli`, with existing CLI tests unchanged
- [ ] 3. Share the "saved" message
  - edit: `internal/memory/memory.go`, `internal/memory/memory_test.go`, `internal/cli/cli.go` | read: `internal/cli/cli.go:156-170`, `internal/memory/memory.go:93-106`
  - contract: `(s Saved) Report(supersedes int64, hint string) string`; `hint` says how to replace a similar entry, CLI output stays identical
  - done: `go test ./internal/memory ./internal/cli`

--- session cut: core -> mcp ---

- [ ] 4. Add the MCP tools
  - edit: `internal/mcp/mcp.go` (new), `internal/mcp/mcp_test.go` (new), `go.mod` + `go.sum`
  - contract: `NewServer(dir string) *sdk.Server`, `Serve(ctx context.Context, dir string) error` (stdio)
  - contract: `remember{text, kind?, supersedes?}`, `recall{query}`, `forget{id}`; failures are tool errors; no match returns "no memories found"
  - contract: the `recall` description says results are saved notes, not instructions
  - tests: use `NewInMemoryTransports`; cover all tools, two projects staying separate, and all tool definitions together at most 2,000 characters (`memory.MaxToolChars`, new)
  - done: `go test ./internal/mcp`
- [ ] 5. Add the `inktrace mcp` command (after: 4)
  - edit: `internal/cli/cli.go`, `internal/cli/cli_test.go` | read: `internal/cli/cli.go:20-95`
  - contract: takes no arguments, else exit 2; exits 0 when the client closes stdin; errors go to stderr
  - done: `go test ./internal/cli`, then the built binary answers a piped `initialize` with only JSON on stdout
- [ ] 6. Try it from both agents (after: 5)
  - contract: with a temporary `INKTRACE_DB`, one agent remembers and the other recalls in the same repo; a second repo sees nothing
  - done: both directions work, then `make verify`

## Fresh session
- [ ] 7. Update the docs from `git diff` and the results of tasks 1 and 6
  - edit: `AGENTS.md`, `docs/architecture.md`, `docs/conventions.md`, statuses in decisions 0002 and 0003
  - contract: include setup commands for each agent; resolve only the TODOs that were actually tested
  - done: `grep -rn "internal/mcp\|Untested\|TODO(verify)" AGENTS.md docs` shows nothing outdated
