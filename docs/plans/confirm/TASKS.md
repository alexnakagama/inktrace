# Tasks: confirm a memory
Status: not started

- [ ] 1. Add `Confirm` to the core
  - edit: `internal/memory/memory.go`, `internal/memory/memory_test.go` | read: `internal/memory/memory.go:356-383`, `internal/memory/memory.go:430-443`, `internal/memory/memory.go:575-616`, `internal/memory/files.go:39-70`, `internal/memory/memory_test.go:163-191`, `internal/memory/memory_test.go:593-604`
  - contract: `(s *Service) Confirm(ctx context.Context, projectID, id int64) error` — `Get`, `visible`, `hashFiles(s.root, s.root, paths)`, `SetFiles`
  - contract: errors start `confirm #ID: `; no files gives `it names no files, so it is never marked`; `SetFiles` returning false gives `ErrNotFound`; id <= 0 gives `confirm: invalid id N`; no project gives `errNoProject`; no root gives the error `hash` uses
  - cases: stale entry gets new hashes, same paths and order; unmarked entry succeeds; deleted file fails with no `SetFiles` call; global; another project's entry; `s.dir` a subfolder of the root
  - done: `go test ./internal/memory -run TestConfirm`

--- session cut: memory -> workspace, cli ---

- [ ] 2. Add the `confirm` command (after: 1)
  - edit: `internal/workspace/workspace.go`, `internal/cli/cli.go` | read: `internal/workspace/workspace.go:304-313`, `internal/cli/cli.go:21-54`, `internal/cli/cli.go:122-171`, `internal/cli/cli.go:462-483`
  - contract: `(w *Workspace) Confirm(ctx context.Context, id int64) error`
  - contract: prints `confirmed #ID`, exit 0; wrong argument count prints `inktrace: confirm takes one id` + usage, exit 2; share the `forget` id parsing
  - contract: help line `inktrace confirm ID`, saying the memory is still right after its files changed
  - done: `go build ./... && go run ./cmd/inktrace help | grep 'confirm ID'`
- [ ] 3. Cover it end to end (after: 2)
  - edit: `internal/cli/cli_test.go`, `internal/workspace/workspace_test.go` | read: `internal/cli/cli_test.go:157-178`, `internal/cli/cli_test.go:289-333`, `internal/cli/cli_test.go:480-522`, `internal/workspace/workspace_test.go:186-248`
  - cases: edit, `confirm '#1'` from a subfolder, then `list --stale` is empty and text, kind and provenance are unchanged; a later edit marks it again; deleted file exits 1 and keeps the mark; id of another project; superseded id; usage errors for no id, two ids, `one`, `0`
  - done: `go test ./internal/cli ./internal/workspace -run 'TestConfirm|TestErrors|TestStaleMark'`

## Fresh session
- [ ] 4. Update the docs from `git diff` + `PLAN.md`
  - edit: `README.md` (command list, "If it is still right" at 152), `AGENTS.md` (status), `docs/architecture.md` (stale mark at 133-137), `docs/decisions/0003-budgeted-curated-memory.md` (dated amendment after 159)
  - done: `make verify`; `grep -ln 'inktrace confirm' README.md AGENTS.md docs/architecture.md docs/decisions/0003-*.md` lists all four
