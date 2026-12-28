Status: done 2026-12-27
# Forget a project (`inktrace project forget [--yes] NAME`)
**Goal:** Erase one project and all its memories for good, from any folder, also when its own folder is gone.   **ADR:** `docs/decisions/0003-budgeted-curated-memory.md` (no change needed)

## Decisions
- CLI only — MCP keeps exactly three tools, and an agent must not erase a whole project.
- Without `--yes` nothing is erased: it prints the report to stdout, `nothing erased; add --yes to erase it` to stderr, and exits 1. No prompt, so scripts work. Chosen by the user.
- The report has the counts and every alias (paths, git directories, origins), because clones share one project and lose their memories too.
- `NAME` is what `inktrace projects` prints: a path, a git directory, an origin, or `project N` for a project with no aliases. Any other recorded path of the project works too. Matches are exact: a subfolder is not found.
- The folder may still exist, unlike in `project link`. Its next save starts a new, empty project.
- No project, or more than one, matches: fail and erase nothing.
- Superseded entries go too. Global memories stay, including one that superseded an entry of this project.
- Lookup, counts and deletes share one transaction. It uses the same FTS `secure-delete` and WAL truncation as `forget`, also when the project has no memories, since paths are erased too.
- `workspace` calls `store` directly, as `LinkProject` does; `memory.Store` does not change.

## Assumptions
- `global` is not a valid `NAME`; it fails as an unknown project.
- A quoted name from `inktrace projects` must be given unquoted by the user (shell `$'...'`).

## Touches
- `internal/project/project.go`, `internal/store/store.go`, `internal/store/projects.go`, `internal/workspace/workspace.go`, `internal/cli/cli.go` (modify)
- the `_test.go` files of those packages (modify)
- `README.md`, `AGENTS.md`, `docs/architecture.md` (modify)

## Risks
- ⚠ An MCP server already running in that project keeps the old project id. Its next save should fail on the foreign key (ids are never reused) until the agent restarts. Task 2 tests that it fails; the docs say to restart.
- Importing an older export brings the project back, as with `forget`.
- `inktrace forget ID` and `inktrace project forget NAME` look alike; `--yes` and the usage errors keep them apart.
