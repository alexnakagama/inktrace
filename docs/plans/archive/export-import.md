Status: done 2026-12-27
# Export and import
**Goal:** `inktrace export FILE` writes every project's memories and the global ones to a JSON file; `inktrace import [--dry-run] FILE` merges such a file into the database, on this or another machine.
**ADR:** [0003](../../decisions/0003-budgeted-curated-memory.md) ("Room to grow": `uid`); new 0004 in task 8.
## Decisions
- One versioned JSON file, not a copy of the SQLite file — a copy can only replace a database, not merge into one.
- Import only adds. A known `uid` keeps its local text and place, so running it twice changes nothing.
- Supersession only moves forward: a current local entry becomes superseded if the file says so; a superseded one never becomes current again.
- An entry with the kind and text of a current one in the same project or scope is not added; links to its `uid` go to the local entry.
- A file project is matched by, in order: (1) the local project already holding one of its `uid`s, (2) its portable `origin`, meaning one that is not an absolute path, (3) only without a portable origin, its path or git-dir. No match creates a project.
- If a step finds two projects, or step 3 finds one that has a portable origin, the project is skipped and reported, and the rest is imported — "if unclear, fail instead of guessing", without blocking the whole file.
- A created project gets only its portable origin, or else only its path and git-dir aliases. Another machine's paths would clash there; without an origin they are what lets `project link OLD_PATH` attach the new folder.
- Superseded entries are exported too, with their time — otherwise a replaced memory stays current on the other machine.
- `Recent` sorts by `created_at`, then `id` — by `id` alone, old imported entries would push newer local ones out of the digest.
- The whole import is one transaction; `--dry-run` rolls it back, so its counts are exact.
- CLI only, all projects, no MCP tool. The file is created with mode 0600 and never overwrites one.
## Assumptions
- ⚠ No single-project export: the purpose is backup and moving machines, not sharing with other people.
- ⚠ Importing an old backup brings back memories forgotten since. Nothing records what was forgotten; the docs say so.
- ⚠ Two machines with different projects at the same path, both without a remote, are treated as one project.
- The usage log is not exported. Encryption is left to the user.
## Touches
- `internal/memory/export.go`, `internal/store/export.go`, `internal/store/import.go` and their tests (new)
- `internal/memory/memory.go`, `internal/memory/memory_test.go`, `internal/store/store.go`, `internal/store/store_test.go`, `internal/workspace/workspace.go`, `internal/cli/cli.go`, `internal/cli/cli_test.go` (modify)
- `AGENTS.md`, `README.md`, `docs/architecture.md` (modify), `docs/decisions/0004-export-format.md` (new)
## Risks
- The file is untrusted input that ends up in agents' context: validate it all before writing, and tell users to import only files they trust.
- `forget` leaves `superseded_by` pointing to an erased id. Export must still mark such an entry superseded, and import stores `0` for it (every query only tests for NULL).
- Two machines may have superseded the same pair in opposite directions; applying both would hide both entries.
