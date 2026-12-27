# Tasks: List memories
Status: not started

- [ ] 1. Add `List` to the core, sharing the kind check with `Remember`
  - edit: `internal/memory/memory.go`, `internal/memory/memory_test.go` | read: `internal/memory/memory.go:220-245,568-650,662-693`, `internal/memory/memory_test.go:15-41,97-106,570-660,711-737`
  - contract: `func (s *Service) List(ctx context.Context, projectID int64, kind string) (string, error)` — `kind == ""` is every kind; id 0 gives global only; id < 0 is `errNoProject`
  - contract: calls `s.store.Recent(ctx, projectID, kinds, math.MaxInt)`, drops entries failing `visible(m, projectID)`, never calls `logUsage`
  - contract: `func checkKind(kind string) error` — holds the "unknown kind" error now at `memory.go:240-241`
  - test: over `MaxDigestChars` of titles all shown; other project's entry dropped; global and stale labels; kind filter; unknown kind; no usage row; store error
  - done: `go test ./internal/memory -run 'TestList|TestRemember' -count=1`

--- session cut: memory -> workspace, cli ---

- [ ] 2. Add `workspace.List`
  - edit: `internal/workspace/workspace.go`, `internal/workspace/workspace_test.go` | read: `internal/workspace/workspace.go:42-58,122-137`, `internal/workspace/workspace_test.go:18-115`
  - contract: `func List(ctx context.Context, dir, kind string) (string, error)` — as `Digest`: `openDatabase`, `FindProject`, but no `WithUsageLog`
  - test: two projects and a global memory in a real database, each lists only its own plus the global; an unknown folder records no project
  - done: `go test ./internal/workspace -run TestList -count=1`
- [ ] 3. Add the `list` command
  - edit: `internal/cli/cli.go`, `internal/cli/cli_test.go` | read: `internal/cli/cli.go:19-162,255-272,327-335`, `internal/cli/cli_test.go:11-31,224-251,359-426`
  - contract: `inktrace list [--kind KIND]`; joins the no-argument group at `cli.go:111`; handled beside `digest` in `run`, before `workspace.Open`; prints through `writeFound`
  - contract: usage line `inktrace list [--kind KIND]    list every memory of this project, newest first`
  - test: lists titles; `--kind`; empty database gives exit 0 with the message on stderr; in `TestErrors`, an extra argument is exit 2 and an unknown kind exit 1
  - done: `go test ./internal/cli -run 'TestList|TestErrors' -count=1`

## Fresh session
- [ ] 4. Update the docs from `git diff` + `PLAN.md`
  - edit: `AGENTS.md`, `docs/architecture.md`, `docs/decisions/0003-budgeted-curated-memory.md` | read: `AGENTS.md:6-26`, `docs/architecture.md:5-40,116-131`, `docs/decisions/0003-budgeted-curated-memory.md:84-102`
  - contract: status text, `internal/cli` package row, commands that do not register a project, a `list` data-flow item; dated ADR note that `list` is CLI only and uncapped
  - done: `grep -n 'inktrace list' AGENTS.md docs/architecture.md docs/decisions/0003-*.md` finds all three
- [ ] 5. Run the full check
  - done: `make verify`
