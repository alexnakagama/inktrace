# Tasks: stale marking
Status: not started

- [ ] 1. Add file hashing to the core
  - edit: `internal/memory/files.go`, `files_test.go` (new) | read: `internal/project/project.go:121-127`
  - contract: `type File struct{ Path, Hash string }`; `hashFiles(root, dir string, paths []string) ([]File, error)`; `changed(root string, f File) bool`
  - Resolve symlinks and reject paths outside root, control characters and duplicates. Stat before opening, so a FIFO cannot block. Read through `os.OpenRoot`.
  - done: `go test ./internal/memory -run TestFiles`
- [ ] 2. Store the hashes
  - edit: `internal/store/schema.sql`, `internal/store/store.go`, `internal/memory/memory.go`, plus `store_test.go` and `fakeStore` in `memory_test.go` | read: `store.go:122-158,217-238,448-474`, `store_test.go:62-90,212-283`
  - contract: `Memory.Files []File`; column `file_hashes TEXT NOT NULL DEFAULT '[]'`, parallel to `files`, which stays a list of paths so older binaries can still read it
  - contract: `SetFiles(ctx, projectID, id int64, files []File) (bool, error)` on `Store`; false for a global entry
  - done: `go test ./internal/store -run 'TestMigrate|TestAddAndSearch|TestSetFiles'`
- [ ] 3. Accept files in `Service.Remember`
  - edit: `internal/memory/memory.go`, `memory_test.go` | read: `memory.go:134-235`
  - contract: `(s *Service) WithFiles(root, dir string) *Service`, which leaves `NewService(store)` callers alone; `Remember` hashes the paths in `m.Files`
  - contract: `Saved.FilesUpdated bool`; the report adds "files updated". Global with files, or no root, is an error
  - done: `go test ./internal/memory -run TestRemember`
- [ ] 4. Show the mark
  - edit: `internal/memory/memory.go`, `memory_test.go` | read: `memory.go:325-464`
  - contract: `label(m, stale)` gives `kind[, global][, may be stale]`; `RecallID` adds the line `    files: a.go (changed), b.go`
  - Check only entries about to be printed, once each. Existing caps hold.
  - done: `go test ./internal/memory -run 'TestRecall|TestDigest'`
- [ ] 5. Pass the project root through the workspace
  - edit: `internal/project/project.go`, `internal/workspace/workspace.go`, `workspace_test.go` | read: `workspace.go:25-54,106-112`
  - contract: `project.Root(aliases []Alias) string`, the `KindPath` alias, or "" in a bare repository; `Workspace.Remember` gains a final `files []string`. Update its CLI and MCP callers with `nil`
  - Test: save, edit the file, see the mark in recall and digest, save again, mark gone; also from a subfolder and outside git
  - done: `go test ./internal/workspace && go build ./...`

--- session cut: core -> interfaces ---

- [ ] 6. Add `--file` to the CLI
  - edit: `internal/cli/cli.go`, `cli_test.go` | read: `cli.go:18-93,206-213`
  - contract: repeatable `--file PATH` on `remember`, and in the usage text
  - done: `go test ./internal/cli`
- [ ] 7. Add `files` to MCP
  - edit: `internal/mcp/mcp.go`, `mcp_test.go` | read: `mcp.go:13-56`
  - contract: `Files []string` as `files,omitempty`; the recall description says to check a "may be stale" note against its files and save it again if still true
  - done: `go test ./internal/mcp`

## Fresh session
- [ ] 8. Update `docs/architecture.md` (memory fields, data flow, Planned), decision 0003 (hash, why not commit, limits) and the `AGENTS.md` status
  - done: `make verify`, and the docs match `git diff`
