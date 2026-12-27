# Tasks: Export and import
Status: not started

- [ ] 1. Sort `Recent` by creation time
  - edit: `internal/store/store.go`, `internal/store/store_test.go` | read: `internal/store/store.go:488-520`
  - contract: `ORDER BY m.created_at DESC, m.id DESC`; test an older `CreatedAt` added last
  - done: `go test ./internal/store`
- [ ] 2. Define the file format and its validation
  - edit: `internal/memory/export.go` (new), `internal/memory/export_test.go` (new) | read: `internal/memory/memory.go:221-258,308-326`, `internal/memory/files.go:18-120`, `internal/project/project.go:17-28`
  - contract: `type Export struct { Format string; Version int; Global []ExportedMemory; Projects []ExportedProject }`, snake_case JSON; `Format` is `"inktrace-export"`, `Version` is 1
  - contract: `type ExportedProject struct { Aliases []project.Alias; Memories []ExportedMemory }`; aliases as `{"kind","value"}`
  - contract: `type ExportedMemory struct { UID, Kind, Content, Agent, Session, Commit string; Files []File; CreatedAt int64; Superseded bool; SupersededBy string; SupersededAt int64 }`; `SupersededBy` is a uid, empty if erased; times are Unix seconds, 0 if unknown
  - contract: `func (e Export) Encode(w io.Writer) error` (indented); `func DecodeExport(r io.Reader) (Export, error)` rejects another format, a newer version and trailing data
  - contract: `DecodeExport` applies `Remember`'s limits (share the checks, do not copy them) and `sourceName`; errors name the uid
  - contract: also rejects: empty, over-64-character or repeated uid; `created_at` <= 0; non-hex commit; more than `maxFiles` files, or a path that is not `filepath.IsLocal`; hash neither empty nor 64 hex; files or commit on a global; a global superseded by a project entry; a project with no alias, an unknown alias kind or two origins
  - done: `go test ./internal/memory -run TestExport`
- [ ] 3. Read everything from the store
  - edit: `internal/store/export.go` (new), `internal/store/export_test.go` (new) | read: `internal/store/store.go:257-290,556-623`, `internal/store/schema.sql:1-40`, `internal/store/store_test.go:22-60,138-160`
  - contract: `func (d *DB) Export(ctx context.Context) (memory.Export, error)` — one transaction, entries by id, projects without entries left out
  - done: `go test ./internal/store -run TestExport`
- [ ] 4. Match a file project to a local one
  - edit: `internal/store/import.go` (new), `internal/store/import_test.go` (new) | read: `internal/store/projects.go:39-72,189-255`
  - contract: `func importProject(ctx context.Context, tx *sql.Tx, p memory.ExportedProject) (id int64, unclear bool, err error)` — the order in `PLAN.md`; adds no aliases to a matched project
  - contract: a local-path origin is never matched or stored; if no alias is left to store, unclear
  - done: `go test ./internal/store -run TestImportProject`
- [ ] 5. Import the memories (after: 3, 4)
  - edit: `internal/store/import.go`, `internal/store/import_test.go`, `internal/memory/export.go` (result types) | read: `internal/store/store.go:208-255,313-360`
  - contract: `type ImportResult struct { Added, Known, Superseded int; Skipped []SkippedProject }`, `type SkippedProject struct { Name string; Memories int }`; `Name` is the path, else git-dir, else origin
  - contract: `func (d *DB) Import(ctx context.Context, e memory.Export, dryRun bool) (memory.ImportResult, error)` — insert in `created_at` order, then set links once every uid has a local id
  - contract: `superseded_at` is kept, NULL if 0; a link never crosses projects, except to a global entry, and never forms a cycle; wrap errors with `fullError`
  - done: `go test ./internal/store -run TestImport` covers: round trip into an empty database, second import adds 0, dry run writes nothing, opposite supersessions, erased superseder, full database rolls back

--- session cut: store -> service and CLI ---

- [ ] 6. Expose both through the service and workspace
  - edit: `internal/memory/memory.go`, `internal/memory/memory_test.go` (`fakeStore`), `internal/workspace/workspace.go` | read: `internal/memory/memory.go:98-141,410-425`, `internal/memory/memory_test.go:20-138`, `internal/workspace/workspace.go:86-97`
  - contract: add `Export` and `Import` to `Store`, with the signatures of tasks 3 and 5, and to its comment; `Service` methods of the same names pass through
  - contract: `func Export(ctx context.Context, path string) (int, error)` — `O_EXCL`, 0600, removes a partial file, creates none if there are no memories (0)
  - contract: `func Import(ctx context.Context, path string, dryRun bool) (memory.ImportResult, error)` — decodes before opening the database
  - done: `go test ./internal/memory ./internal/workspace`
- [ ] 7. Add the commands
  - edit: `internal/cli/cli.go`, `internal/cli/cli_test.go` | read: `internal/cli/cli.go:20-170,217-262`, `internal/cli/cli_test.go:14-33,283-375`
  - contract: `export FILE` and `import [--dry-run] FILE`, exactly one argument, no project detection; both in `usage`
  - contract: stdout `exported N memories to FILE` / `imported N memories, M already here, K superseded` (dry run: `would import ...`); no memories: `no memories to export` on stderr, exit 0
  - contract: each skipped project gets a stderr line with its name and count, and the exit code is 1 although the rest was saved
  - done: `go test ./internal/cli -run 'TestExport|TestImport'` covers: export, import into a second `INKTRACE_DB`, then `project link OLD_PATH` for a project without a remote; `recall` in a clone at another path for one with an origin

## Fresh session
- [ ] 8. Write `docs/decisions/0004-export-format.md` and update the docs, from `git diff` + `PLAN.md`
  - edit: `AGENTS.md:9-32`, `README.md:74-117`, `docs/architecture.md:22-33,36-103` | read: `docs/decisions/0002-cli-first-then-mcp.md` (style)
  - contract: README: plain text, import only files you trust, an old backup brings back forgotten memories, `project link` after moving a project without a remote
  - contract: the ADR records shipped behavior, the format's compatibility rule and deviations from `PLAN.md`
  - done: `make verify`
