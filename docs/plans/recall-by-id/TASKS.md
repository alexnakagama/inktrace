# Tasks: recall by id
Status: not started

- [ ] 1. Add the store lookup
  - edit: `internal/store/store.go`, `internal/store/store_test.go` | read: `internal/store/store.go:298-396`
  - contract: `(*DB).Get(ctx context.Context, projectID, id int64) (memory.Memory, error)` — `memory.ErrNotFound` if missing, superseded or another project's
  - done: `go test ./internal/store -run TestGet`
- [ ] 2. Add the core method and change the digest header
  - edit: `internal/memory/memory.go`, `internal/memory/memory_test.go` | read: `internal/memory/memory.go:45-52`, `:100-110`, `:284-335`
  - contract: `Store` gains `Get` (so does the test's `fakeStore`); `(*Service).RecallID(ctx context.Context, projectID, id int64) (string, error)` returns `fullEntry` — rejects id <= 0 and no project; rechecks `visible`
  - done: `go test ./internal/memory`

--- session cut: core -> CLI and MCP ---

- [ ] 3. Expose it in the workspace and CLI
  - edit: `internal/workspace/workspace.go`, `internal/cli/cli.go`, `internal/cli/cli_test.go` | read: `internal/cli/cli.go:18-165`, `internal/workspace/workspace.go:82-90`
  - contract: `(*Workspace).RecallID(ctx context.Context, id int64) (string, error)`; `recall --id ID`, also in `usage` — `--id` with words, or an invalid id, exits 2; not found exits 1
  - done: `go test ./internal/workspace ./internal/cli` (tests cover another project's id and a global one)
- [ ] 4. Expose it in MCP (after: 3)
  - edit: `internal/mcp/mcp.go`, `internal/mcp/mcp_test.go` | read: `internal/mcp/mcp.go:19-48`, `internal/mcp/mcp_test.go:62-140`
  - contract: `recallInput` has `Query string` (`json:"query,omitempty"`) and `ID int64` (`json:"id,omitempty"`) — both or neither is a tool error
  - done: `go test ./internal/mcp` (definitions stay under 2,000 characters; 1,299 before this)

## Fresh session
- [ ] 5. Update `docs/architecture.md`: recall (line 48) and Planned (line 86)
  - done: `make verify`
