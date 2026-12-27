# Tasks: save tracking
Status: not started

- [ ] 1. Log digests that have no memories
  - edit: `internal/memory/memory.go`, `internal/memory/usage_test.go` | read: `internal/memory/memory.go:670-731`, `internal/memory/usage_test.go:70-86`
  - contract: `Digest` logs `UsageDigest` with `Chars` 0, `Cut` 0 when it returns only `digestIntro`; its text is unchanged
  - done: `go test ./internal/memory -run 'TestUsage'` (`TestUsageOfEmptyResults` now expects the row)
- [ ] 2. Log each successful save
  - edit: `internal/memory/usage.go`, `internal/memory/memory.go`, `internal/memory/usage_test.go` | read: `internal/memory/usage.go:12-46`, `internal/memory/memory.go:183-189`, `internal/memory/memory.go:283-316`
  - contract: `UsageSave = "save"`, `UsageSaveDuplicate = "save, duplicate"`, `UsageSaveSuperseding = "save, superseding"`; `s.logUsage(ctx, path, "", 0)` just before each successful return of `Remember`
  - cases: new, duplicate, duplicate with `supersedes` (duplicate), superseding, failed save (no row), logging off (no row), `AddUsage` error (save still succeeds)
  - done: `go test ./internal/memory -run 'TestUsage|TestRemember'`
- [ ] 3. Show saves and empty digests in the summary
  - edit: `internal/memory/usage.go`, `internal/memory/usage_test.go` | read: `internal/memory/usage.go:48-103`, `internal/memory/usage_test.go:147-196`
  - contract: a digest line with empty ones ends `, without memories in N`; no suffix when N is 0
  - contract: last line `saves by agents: N new, N duplicate, N superseding`; shown whenever anything at all is logged, so zero saves is visible
  - done: `go test ./internal/memory -run TestUsageSummary`

--- session cut: memory -> mcp, cli ---

- [ ] 4. Cover it end to end
  - edit: `internal/mcp/mcp_test.go`, `internal/cli/cli_test.go`, `internal/store/schema.sql` | read: `internal/mcp/mcp_test.go:219-238`, `internal/cli/cli_test.go:327-346`, `internal/store/schema.sql:41-49`
  - contract: an MCP `remember` gives `1 new`; a CLI `remember` leaves `0 new`; a digest in an empty database is counted; the `usage` table comment names saves
  - done: `go test ./internal/mcp ./internal/cli ./internal/store`

## Fresh session
- [ ] 5. Update the docs from `git diff` + `PLAN.md`
  - edit: `docs/architecture.md` (usage log, usage), `docs/decisions/0003-budgeted-curated-memory.md` (dated amendment), `AGENTS.md` (usage sentence)
  - done: `make verify`; no doc still says that a digest without memories is not logged
- [ ] 6. Supersede inktrace memory #10, which says saves and empty digests are not logged
  - done: `inktrace recall "usage recorded"` shows only the new entry
