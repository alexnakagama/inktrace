# Tasks: edit a memory's details
Status: not started

- [ ] 1. Add the store update
  - edit: `internal/store/store.go`, `internal/store/store_test.go` | read: `internal/store/store.go:355-374`, `internal/store/store_test.go:425-467`, `internal/store/schema.sql:16-37`
  - contract: `func (d *DB) Update(ctx context.Context, projectID int64, m memory.Memory) (bool, error)` — by `m.ID`, sets `kind`, `files`, `file_hashes`; `m.Scope == ScopeGlobal` also sets `scope='global'`, `project_id=NULL`, `"commit"=''`, any other scope leaves those three alone
  - contract: matches current rows of `projectID` or global ones; false if none; wrap errors with `fullError`
  - test: `TestUpdate` — kind, files, promotion (another project then gets it, search still finds it), a global stays global, superseded and other-project rows untouched
  - done: `go test ./internal/store -run TestUpdate`
- [ ] 2. Add the edit rules to the core (after: 1)
  - edit: `internal/memory/memory.go`, `internal/memory/memory_test.go` | read: `internal/memory/memory.go:152-173,223-241,285-296,356-400,463-507`, `internal/memory/memory_test.go:15-48,94-102,147-155,235-292`
  - contract: add `Update` (signature above) to `Store` and to `fakeStore`
  - contract: `type Edit struct { Kind string; Files []File; NoFiles, Global bool }` — zero fields mean "keep"
  - contract: `func (s *Service) Edit(ctx context.Context, projectID, id int64, e Edit) (string, error)` — errors prefixed `edit #N: `; `Get`, then `visible`, as in `confirm`
  - errors, nothing written: empty `Edit`; `Files` with `NoFiles`; `checkKind`; files on a global result (`s.hash` with the resulting scope); `Global` on a memory with files without `NoFiles` ("... add --no-files" is CLI wording, so say "a global memory cannot have files")
  - duplicate: if kind or scope changed, `FindSame` (project 0 for a global result, else `projectID`); an id other than 0 and `id` → `#M already has this text and kind`
  - returns one line without newline: `edited #12: kind fact -> gotcha; files a.go -> b.go, c.go; project -> global`, only the changed parts, `none` for no files; same paths with new hashes → `files checked again`; no change → `#12 unchanged`, no write
  - done: `go test ./internal/memory -run TestEdit`

--- session cut: core -> cli ---

- [ ] 3. Wire the command (after: 2)
  - edit: `internal/workspace/workspace.go`, `internal/cli/cli.go`, `internal/cli/cli_test.go` | read: `internal/workspace/workspace.go:314-350`, `internal/cli/cli.go:21-59,93-145,180-189,238,510-569`, `internal/cli/cli_test.go:19-45,365-441`
  - contract: `func (w *Workspace) Edit(ctx context.Context, id int64, e memory.Edit) (string, error)`
  - contract: flags `--kind`, `--file` (repeatable), `--no-files`, `--global`; `edit takes one id, after any flags`; no flag set → `edit needs --kind, --file, --no-files or --global`; both exit `exitUsage`
  - contract: prints the returned line to stdout; add `edit` to `usage`
  - test: `TestEdit` — kind keeps the stale mark; `--file` from a subfolder clears it; `--global` with files fails, with `--no-files` shows in another project; duplicate; other project's id; flags after the ID; text and date unchanged in `recall --id`
  - done: `go test ./internal/cli -run TestEdit`

## Fresh session
- [ ] 4. Update the user docs from `git diff` + `PLAN.md`
  - edit: `README.md`, `AGENTS.md` | read: `README.md:165-196`, `AGENTS.md:9-22,198-201`
  - contract: say that `edit` is CLI only, never changes the text, and prints what it changed
  - done: `grep -n "inktrace edit" README.md AGENTS.md`
- [ ] 5. Update the architecture and decisions
  - edit: `docs/architecture.md`, `docs/decisions/0003-budgeted-curated-memory.md`, `docs/decisions/0004-export-format.md` | read: `docs/architecture.md:29,55-66,157-165`, `docs/decisions/0003-budgeted-curated-memory.md:158-171`, `docs/decisions/0004-export-format.md:61-70`
  - contract: dated "Amended" notes: 0003 for in-place edits and one-way scope; 0004 for edits not carrying over to a known `uid`
  - done: `grep -n "inktrace edit" docs/architecture.md docs/decisions/*.md && make verify`
