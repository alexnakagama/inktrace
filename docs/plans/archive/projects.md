Status: done 2026-12-27
# List projects (`inktrace projects`)
**Goal:** Print every project that has memories, with its path and count, so the user can see what the database holds and find the `OLD_PATH` for `project link`.

## Decisions
- CLI only, read-only, no arguments or flags — MCP keeps exactly three tools.
- Uses `openStore`, like `usage` and `prune` — works in any folder, detects and records no project.
- One line per project: `/home/me/api: 12 memories, last saved 2026-12-20`; then `global: 3 memories, last saved …` if there are any. `1 memory` in the singular.
- Counts current memories only, not superseded ones; the date is the newest `created_at` among them, in UTC.
- Newest save first, ties by project id descending; global always last. No cap, as in `list`.
- Projects without current memories are left out — `recall` alone creates such rows, so they are mostly noise.
- Name follows `queryAny`: latest path, else git directory, else origin, else `project ID`. The SQL is shared, not copied.
- Paths are printed whole, not through `projectName` — its 80-character cut would make them useless for `project link`. A name with a non-printable character is printed with `strconv.Quote`, so it cannot fake a line or send terminal codes.
- Nothing to show: `no memories found` on stderr, exit 0. Not in the usage log.

## Assumptions
- A project with several clones shows only its latest path.
- Folders that no longer exist are not marked; a missing folder may just be an unmounted disk.

## Touches
- `internal/memory/memory.go`, `internal/store/store.go`, `internal/workspace/workspace.go`, `internal/cli/cli.go` (modify)
- `internal/memory/memory_test.go`, `internal/store/store_test.go`, `internal/cli/cli_test.go` (modify)
- `README.md`, `AGENTS.md`, `docs/architecture.md` (modify)

## Risks
- `projects` is one letter away from `project link`; `inktrace project` alone must stay a usage error (`TestErrors` covers it).
- An origin-only name (possible after an import) is not a valid `OLD_PATH`; the docs should promise paths only.
