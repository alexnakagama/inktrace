# Tasks: Usage size log
Status: not started

- [ ] 1. Store usage rows
  - edit: `internal/memory/usage.go` (new, type only), `internal/store/schema.sql`, `internal/store/usage.go` (new); test: `internal/store/usage_test.go` (new) | read: `internal/store/store.go:54-109`, `internal/store/store.go:374-397`, `internal/store/store_test.go:22-30`
  - contract: `type Usage struct { At time.Time; Path string; Chars, Cut int }`; `const UsageDigest, UsageRecall, UsageRecallID = "digest", "recall", "recall by id"`
  - contract: table `usage (id INTEGER PRIMARY KEY, at INTEGER NOT NULL, path TEXT NOT NULL, chars INTEGER NOT NULL, cut INTEGER NOT NULL)`, `at` in unix seconds
  - contract: `(d *DB) AddUsage(ctx context.Context, u memory.Usage, before time.Time) error` — one transaction: delete rows older than `before`, insert `u`
  - contract: `(d *DB) UsageSince(ctx context.Context, since time.Time) ([]memory.Usage, error)` — oldest first
  - test: round trip; expired rows go; with another connection holding `BEGIN IMMEDIATE`, a 500 ms context makes `AddUsage` return within 2 s
  - done: `go test ./internal/store -run 'Usage|TestMigrate'`

- [ ] 2. Log digests and recalls in the core
  - edit: `internal/memory/memory.go`, `internal/memory/usage.go`; test: `internal/memory/memory_test.go` (fakeStore), `internal/memory/usage_test.go` (new) | read: `internal/memory/memory.go:118-157`, `:403-488`, `:566-624`, `internal/memory/memory_test.go:15-50`
  - contract: add `AddUsage` and `UsageSince` to `Store`, with the signatures from task 1, and to its doc comment
  - contract: `(s *Service) WithUsageLog() *Service` — returns a copy, like `WithFiles`
  - contract: `recallText(found []Memory) (text string, cut int)`; `RecallAll` drops `cut`
  - contract: `(s *Service) logUsage(ctx context.Context, path, text string, cut int)` — no-op unless enabled; counts runes; `context.WithTimeout` 500 ms; drops errors
  - contract: `Digest` logs non-empty output, `cut` = visible entries left out; `Recall` logs empty results too; `RecallID` logs `cut` 0
  - test: exact `cut` for capped output; off by default; a failing `AddUsage` changes neither text nor error; nothing logged on error
  - done: `go test ./internal/memory`

- [ ] 3. Summarize usage in the core (after: 2)
  - edit: `internal/memory/usage.go`; test: `internal/memory/usage_test.go`
  - contract: `(s *Service) Usage(ctx context.Context) (string, error)` — "" when there are no rows; covers `usageKept = 90 * 24 * time.Hour`
  - contract: header `last 90 days, sizes in characters (about 4 per token)`, then one line per path that has rows, in the order digest, recall, recall by id
  - contract: `digest: 42 times, median 812, p90 1990, max 2000 (cap 2000), entries cut in 5`; `recall` lines use cap 3000, and `recall` appends `, nothing found in 9`
  - contract: nearest-rank percentiles over non-empty outputs; all empty gives `recall: 9 times, nothing found in 9`
  - done: `go test ./internal/memory -run Usage`

--- session cut: core -> workspace, mcp, cli ---

- [ ] 4. Turn logging on for the digest and MCP recall (after: 2)
  - edit: `internal/workspace/workspace.go`, `internal/mcp/mcp.go`; test: `internal/workspace/workspace_test.go`, `internal/mcp/mcp_test.go` | read: `internal/workspace/workspace.go:42-69`, `:136-168`, `internal/mcp/mcp.go:77-92`, `internal/mcp/mcp_test.go:19-106`
  - contract: `workspace.Digest` uses `newService(...).WithUsageLog()`
  - contract: `(w *Workspace) LogUsage()` — logs this Workspace's later recalls; called in `addTool` next to `SetSource`
  - contract: `workspace.Usage(ctx context.Context) (string, error)` — `openStore` only, like `Prune`
  - test: digest plus MCP recalls appear in `workspace.Usage`; a plain `Workspace.Recall` does not; an unknown folder's digest still records no project
  - done: `go test ./internal/workspace ./internal/mcp`

- [ ] 5. Add `inktrace usage` (after: 3, 4)
  - edit: `internal/cli/cli.go`; test: `internal/cli/cli_test.go` | read: `internal/cli/cli.go:18-41`, `:91-112`, `:138-177`, `internal/cli/cli_test.go:251-287`, `:336-350`
  - contract: `usageReport(ctx context.Context, stdout, stderr io.Writer) error` — the name `usage` is taken by the help text
  - contract: no arguments or flags (else exit 2); no rows prints `no usage recorded` to stderr, exit 0; works in a folder where project detection fails
  - done: `go test ./internal/cli`

## Fresh session
- [ ] 6. Update the docs from `git diff` + `PLAN.md` (no new ADR; amend 0003)
  - edit: `docs/architecture.md`, `docs/decisions/0003-budgeted-curated-memory.md`, `AGENTS.md` | read: `docs/architecture.md:5-36`, `:113-133`, `docs/decisions/0003-budgeted-curated-memory.md:188-204`, `AGENTS.md:6-20`
  - contract: ADR "Unverified" says logging exists, since which date, and to run `inktrace usage` after two weeks; the cap question stays open
  - done: `make verify`, and the docs match shipped behavior, including deviations from `PLAN.md`
