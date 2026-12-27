# Tasks: looser search
Status: not started

- [ ] 1. Stem words in new databases
  - edit: `internal/store/schema.sql`, `internal/store/store_test.go` | read: `internal/store/schema.sql:51-53`, `internal/store/store_test.go:45-116`
  - contract: `memories_fts` gains `tokenize = 'porter unicode61'`; "failing test" finds "Tests fail …"
  - done: `go test ./internal/store -run 'TestAddAndSearch|TestSearch|TestSimilar|TestPurgeErasesWords|TestDeleteErasesText'`
- [ ] 2. Rebuild the index of an existing database on open
  - edit: `internal/store/store.go`, `internal/store/store_test.go` | read: `internal/store/store.go:50-157`, `internal/store/store_test.go:240-289,456-484`
  - contract: `stemIndex(ctx context.Context, db *sql.DB) error`, called after `migrate` inside the BUSY retry loop
  - contract: no-op if the `sqlite_master` SQL of `memories_fts` has `porter`; re-check inside the transaction
  - contract: skip if `max_page_count - page_count + freelist_count` < a quarter of `max_page_count`
  - contract: else drop, create, `'rebuild'` in one transaction; `isCode(err, sqlite3.SQLITE_FULL)` returns nil
  - test: old index (literal old `CREATE VIRTUAL TABLE`) is upgraded and finds word forms; add, delete and reopen still work; a near-full one opens with its old index and still searches
  - done: `go test ./internal/store -run 'TestMigrate|TestStemIndex|TestConcurrentProcesses|DiskCap'`
- [ ] 3. Add any-word search to the store
  - edit: `internal/store/store.go`, `internal/store/store_test.go` | read: `internal/store/store.go:451-490,520-537,603-623`, `internal/store/store_test.go:1117-1177`
  - contract: `(d *DB) SearchAny(ctx context.Context, projectID int64, query string, limit int) ([]memory.Memory, error)` — words of 2+ characters joined with `OR`
  - contract: `(d *DB) SearchAllAny(ctx context.Context, query string, limit int) ([]memory.Memory, error)` — same, sets `Project`; share the SQL with `SearchAll`
  - test: best match first; superseded entries and, for `SearchAny`, other projects' entries never appear
  - done: `go test ./internal/store -run 'TestSearch'`

--- session cut: store -> memory ---

- [ ] 4. Fall back to closest matches in recall
  - edit: `internal/memory/memory.go`, `internal/memory/usage.go`, `internal/memory/memory_test.go` | read: `internal/memory/memory.go:92-150,453-528`, `internal/memory/usage.go:12-105`, `internal/memory/memory_test.go:116-141,394-430,838-892`
  - contract: `Store` gains `SearchAny` and `SearchAllAny` as in task 3, with its doc comment updated
  - contract: `Recall` and `RecallAll` call them with limit `closestShown = 5` only when the first search is empty; `Recall` applies the `visible` filter to both
  - contract: output is `no memory has all of these words; closest matches:\n` then `titleEntry` lines, within `MaxRecallChars`; still `""` when nothing matches
  - contract: `UsageClosest = "recall, closest matches"` logged instead of `UsageRecall`, with cut 0; `Usage` lists it after `UsageRecall`
  - test: fallback not called when the first search finds something; another project's entry from the fake store is dropped; stale mark shown; usage line
  - done: `go test ./internal/memory`

--- session cut: memory -> mcp and docs ---

- [ ] 5. Describe it to agents
  - edit: `internal/mcp/mcp.go`, `internal/mcp/mcp_test.go` | read: `internal/mcp/mcp.go:24-27`, `internal/mcp/mcp_test.go:92-110,192-235`
  - contract: `Query` schema text: `words to find; if no memory has them all, the closest are listed`
  - test: one `recall` with a word that matches nothing returns the header and a title
  - done: `go test ./internal/mcp`

## Fresh session
- [ ] 6. Update the docs from `git diff` + `PLAN.md`
  - edit: `README.md`, `docs/architecture.md`, `docs/decisions/0003-budgeted-curated-memory.md` | read: `README.md:174-178`, `docs/architecture.md:96-111,145-160,186-200`, ADR 0003 lines 80-125
  - contract: ADR gets a dated **Amended** note: stemming, the fallback and its caps, the skipped rebuild, the measurements
  - done: `make verify`, then with `INKTRACE_DB` set to a scratch file, save the timezone note and see `go run ./cmd/inktrace recall "timezone bug"` list it
