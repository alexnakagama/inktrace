# Tasks: forget, superseding and similar-entry warnings
Status: not started

- [ ] 1. Add erasing delete to the store
  - edit: `internal/store/store.go`, `internal/store/store_test.go`, `internal/memory/memory.go` | read: `store.go:61-73,139-162`, `store_test.go:111-177`
  - contract: `var memory.ErrNotFound`; `(*DB) Delete(ctx, projectID, id int64) error`; set FTS5 `secure-delete` in the same transaction, before the delete
  - done: `go test ./internal/store -run 'TestDelete|TestDefaultPragmas'` (text absent from db and WAL files; other project's id fails; works at the disk cap)
- [ ] 2. Add `Forget` to the core
  - edit: `internal/memory/memory.go`, `internal/memory/memory_test.go` | read: `memory.go:50-99`, `memory_test.go:1-72`
  - contract: `Store` gains `Delete`; `(*Service) Forget(ctx, projectID, id int64) error`; rejects ids <= 0; superseded entries can be forgotten
  - done: `go test ./internal/memory -run TestForget`
- [ ] 3. Add the `forget` command
  - edit: `internal/cli/cli.go`, `internal/cli/cli_test.go` | read: `cli.go:19-120`, `cli_test.go:12-76`
  - contract: `parseID(s string) (int64, error)`; exactly one argument; bad id exits 2, not found exits 1; prints `forgot #12`
  - done: `go test ./internal/cli -run 'TestForget|TestErrors'`

--- session cut: forget -> superseding ---

- [ ] 4. Add superseding and lookups to the store
  - edit: `internal/store/store.go`, `internal/store/store_test.go` | read: `store.go:139-217`, `store_test.go:38-129`
  - contract: `Replace(ctx, m memory.Memory, oldID int64) (int64, error)`, insert and link in one transaction
  - contract: `Supersede(ctx, projectID, oldID, newID int64) error`; both return `ErrNotFound` unless the old entry is current and in the project
  - contract: `FindSame(ctx, projectID int64, kind, content string) (int64, error)`, 0 if none; `Similar(ctx, projectID int64, content string, limit int) ([]memory.Memory, error)`, matching any word
  - done: `go test ./internal/store -run 'TestReplace|TestSupersede|TestFindSame|TestSimilar'` (failed `Replace` saves nothing)
- [ ] 5. Change the `Remember` signature and its callers, with no new behavior
  - edit: `internal/memory/memory.go:69`, `internal/cli/cli.go:103`, tests at `memory_test.go:45,66` and `store_test.go:40,142`
  - contract: `Remember(ctx, m Memory, supersedes int64) (Saved, error)`; `type Saved struct { ID int64; Duplicate bool; Similar string }`; 0 means supersede nothing
  - done: `go vet ./... && go test ./...`
- [ ] 6. Implement duplicates, similar entries and superseding in the core
  - edit: `internal/memory/memory.go`, `internal/memory/memory_test.go`, `internal/store/store_test.go` | read: `memory.go:50-155`, `store_test.go:131-221`
  - contract: `Store` gains the four methods from task 4; the project filter is also applied to `Similar`; the superseded entry is not listed; superseding an exact duplicate of itself is a no-op
  - note: `TestDiskCap` saves identical text, so make each entry unique; check `TestWriterProcess` too
  - done: `go test ./internal/memory ./internal/store`
- [ ] 7. Add `--supersedes` and the new output to `remember`
  - edit: `internal/cli/cli.go`, `internal/cli/cli_test.go` | read: `cli.go:19-120`
  - contract: prints `saved #9`, `saved #9, superseding #4` or `already saved as #7`; similar titles follow on stdout with a `--supersedes` hint
  - done: `go test ./internal/cli`

## Fresh session
- [ ] 8. Update the docs and remove "planned" labels
  - edit: `AGENTS.md:7-9`, `docs/architecture.md:3-50`, `docs/decisions/0002-cli-first-then-mcp.md:3`
  - done: `make verify`, and the docs match `git diff`
