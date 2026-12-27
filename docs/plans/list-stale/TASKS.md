# Tasks: list stale memories
Status: not started

- [ ] 1. Filter the list to stale entries in the core
  - edit: `internal/memory/memory.go`, `internal/memory/memory_test.go`, `internal/workspace/workspace.go` (pass `false`) | read: `internal/memory/memory.go:651-671`, `internal/memory/memory.go:739-766`, `internal/memory/memory_test.go:732-797`
  - contract: `(s *Service) List(ctx context.Context, projectID int64, kind string, onlyStale bool) (string, error)` — when true, `titleEntry` + `fileLine` of stale entries only; hash each file once
  - cases: `#2 [decision, may be stale] port is 80\n    files: a.go (changed), b.go\n`; unchanged and file-less entries left out; combined with `kind`; another project's stale entry never shown; no root gives `""`; `false` output unchanged
  - done: `go test ./internal/memory -run TestList`

--- session cut: memory -> workspace, cli ---

- [ ] 2. Add the `--stale` flag
  - edit: `internal/workspace/workspace.go`, `internal/workspace/workspace_test.go`, `internal/cli/cli.go` | read: `internal/workspace/workspace.go:96-110`, `internal/cli/cli.go:85-112`, `internal/cli/cli.go:428-453`, `internal/cli/cli.go:508-516`
  - contract: `workspace.List(ctx context.Context, dir, kind string, onlyStale bool) (string, error)`; `--stale` is a bool flag of `list` only
  - contract: an empty result with `--stale` prints `no stale memories found` to stderr, exit 0; other empty results keep `no memories found`
  - contract: help line `inktrace list [--kind KIND] [--stale]`, saying `--stale` keeps only those whose files changed
  - done: `go test ./internal/workspace ./internal/cli`
- [ ] 3. Cover it end to end
  - edit: `internal/cli/cli_test.go` | read: `internal/cli/cli_test.go:207-287`
  - cases: nothing stale; one of two memories stale after an edit; its file deleted; `--stale --kind` with another kind; saving the same text and files again clears it; `recall --stale x` is a usage error
  - done: `go test ./internal/cli -run 'TestList|TestFiles'`

## Fresh session
- [ ] 4. Update the docs from `git diff` + `PLAN.md`
  - edit: `README.md` (command list, the three fixes), `AGENTS.md` (list sentence), `docs/architecture.md` (list, stale mark), `docs/decisions/0003-budgeted-curated-memory.md` (dated amendment)
  - done: `make verify`; `grep -n -- '--stale' README.md AGENTS.md docs/architecture.md docs/decisions/0003-*.md` finds all four
