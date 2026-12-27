# Tasks: purge superseded entries
Status: not started

- [ ] 1. Add `superseded_at` and fill it in
  - edit: `internal/store/schema.sql`, `internal/store/store.go`, `internal/store/store_test.go` | read: `store.go:122-132,214-234`, `schema.sql:16-34`
  - contract: `migrate` runs the schema, then, if the column is missing, `ALTER TABLE` plus a one-time backfill, then creates partial index `memories_superseded ON memories (superseded_at) WHERE superseded_by IS NOT NULL`, all in its one transaction
  - contract: create the index in Go, not `schema.sql`, which runs before an old database has the column
  - contract: `supersede` also sets `superseded_at = unixepoch()`; its signature stays the same
  - done: `go test ./internal/store -run 'TestMigrate|TestSupersede|TestReplace'` (new `TestMigrate` opens an old-schema file twice)
- [ ] 2. Add `Purge` to the store
  - edit: `internal/store/store.go`, `internal/store/store_test.go` | read: `store.go:262-294`, `store_test.go:320-354`
  - contract: `(d *DB) Purge(ctx context.Context, before time.Time, dryRun bool) (int, error)`; a zero `before` means any age, including entries with no date
  - contract: count first and return without writing if there are none; share `Delete`'s FTS secure-delete, transaction and WAL checkpoint through a helper
  - done: `go test ./internal/store -run 'TestPurge|TestDelete'` (covers: active entries kept, text gone from the files, saving works again after a purge at the cap)
- [ ] 3. Apply the rule in the core
  - edit: `internal/memory/memory.go`, `internal/memory/memory_test.go` | read: `memory.go:16-24,96-111,208-222`, `memory_test.go:14-80`
  - contract: add `Purge` to `Store` and `fakeStore`; `const SupersededTTL = 180 * 24 * time.Hour`; `(s *Service) Prune(ctx context.Context, dryRun bool) (int, error)`
  - done: `go test ./internal/memory -run 'TestRemember|TestPrune'`

--- session cut: core -> CLI ---

- [ ] 4. Add the `prune` command
  - edit: `internal/workspace/workspace.go`, `internal/cli/cli.go`, `internal/cli/cli_test.go` | read: `workspace.go:38-70,103-112`, `cli.go:18-31,59-87,124-147`, `cli_test.go:185-192`
  - contract: `workspace.Prune(ctx context.Context, dryRun bool) (int, error)` opens the database without `project.Detect`
  - contract: prints `pruned N superseded entries` or `would prune N superseded entries`; extra arguments are a usage error
  - contract: in `TestErrors`, replace the `{"prune"}` case with `{"prune", "here"}` and an unknown command
  - done: `go test ./internal/cli ./internal/workspace -run 'TestPrune|TestErrors|TestWorkspace'`
- [ ] 5. Suggest `prune` when the database is full
  - edit: `internal/store/store.go`, `internal/store/store_test.go` | read: `store.go:236-241`, `store_test.go:356-378`
  - contract: `fullError` keeps "database is full" and adds that `inktrace prune` erases superseded entries
  - done: `go test ./internal/store -run 'TestDiskCap|TestDeleteAtDiskCap'`

## Fresh session
- [ ] 6. Update `AGENTS.md`, `docs/architecture.md` (fields, forget, Planned) and ADR 0003 (`prune` ignores age)
  - done: `make verify` passes, and "Planned" lists only stale marking for superseded-entry work
