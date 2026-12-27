# Tasks: Provenance
Status: not started

- [ ] 1. Clean provenance on save and print it in recall by id
  - edit: `internal/memory/memory.go`, `internal/memory/memory_test.go` | read: `internal/memory/memory.go:199-280`, `:489-520`, `:589-605`; `internal/memory/memory_test.go:413-507`
  - contract: `Remember` reduces `Agent` and `Session` to one line of at most 64 runes and clears `Commit` for global scope; never an error
  - contract: `provenanceLine(m Memory) string` — `"    saved by: claude-code, session S, at commit 0123456789ab\n"`; empty parts are left out, `""` if all are; without an agent it starts `"    saved: "`
  - contract: `entryText` appends it after the files line and counts it in `MaxRecallChars`; `Recall`, `Digest` and similar entries do not change
  - done: `go test ./internal/memory -run 'TestProvenance|TestRecallID|TestRemember'` (add `TestProvenance`)
- [ ] 2. Add a `HEAD` helper
  - edit: `internal/project/project.go`, `internal/project/project_test.go` | read: `internal/project/project.go:141-170`; `internal/project/project_test.go:29-53`
  - contract: `Head(ctx context.Context, dir string) string` — `git rev-parse --verify --quiet HEAD`; `""` outside git, without commits, or on any failure
  - done: `go test ./internal/project -run TestHead` (new)
- [ ] 3. Pass source and commit through the workspace (after: 1, 2)
  - edit: `internal/workspace/workspace.go`, `internal/workspace/workspace_test.go` | read: `internal/workspace/workspace.go:17-37`, `:132-156`; `internal/workspace/workspace_test.go:17-60`
  - contract: `(w *Workspace) SetSource(agent, session string)`; `Workspace` also keeps `dir`; `Remember` sets `Agent`, `Session` and, unless global, `Commit: project.Head(ctx, w.dir)`; its signature stays
  - done: `go test ./internal/workspace -run TestProvenance` (new; one repo with a commit, one folder outside git, one global save)

--- session cut: core -> mcp ---

- [ ] 4. Read agent and session from the MCP request (after: 3)
  - edit: `internal/mcp/mcp.go`, `internal/mcp/mcp_test.go` | read: `internal/mcp/mcp.go:74-95`; `internal/mcp/mcp_test.go:18-99`
  - contract: `source(req *sdk.CallToolRequest) (agent, session string)`, from `req.Session.InitializeParams()` (it and `ClientInfo` may be nil) and `req.Params.Meta["threadId"]` (ignore a non-string); `addTool` calls `ws.SetSource(source(req))` after `Open`
  - contract: in `TestTools`, recall by id gains `"    saved by: test\n"`; clear `CLAUDE_CODE_SESSION_ID` in `isolate`
  - done: `go test ./internal/mcp` (add `TestProvenance`: `threadId`; env with client `claude-code`; env ignored for another client)
- [ ] 5. Check with both agents, using `INKTRACE_DB` in a temp folder and a scratch repo with a commit (after: 4)
  - contract: one `claude -p` and one `codex exec` save; `recall --id` in the CLI shows each agent, session id and commit
  - done: both lines match the session ids the agents report; `make verify`

## Fresh session
- [ ] 6. Update the docs from `git diff` and `PLAN.md`
  - edit: `docs/architecture.md` (recall by id `:97-99`, memory fields `:128`, open question `:170-172`), `docs/decisions/0003-budgeted-curated-memory.md` (follow-up `:201`), `AGENTS.md` (status)
  - done: records shipped behavior, the measured table and the `/clear` limit; `grep -n 'Neither the CLI nor MCP fills' docs/architecture.md` finds nothing
