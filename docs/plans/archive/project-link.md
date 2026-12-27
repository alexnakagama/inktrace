Status: done 2026-12-26

# `inktrace project link`

**Goal:** `inktrace project link [--merge] OLD_PATH`, run in a moved folder, gives it back the memories saved at its old path.
**ADR:** `docs/decisions/0003-budgeted-curated-memory.md:139`

## Decisions
- The old project keeps its id; the new folder's aliases are pointed at it, in one transaction.
- If the new folder already got its own project: replaced when it has no memories, otherwise refused with the count. `--merge` moves them.
- The old project is named by its old path only; no listing.
- Aliases of the old project at or under `OLD_PATH` are dropped, so a different repo created there later does not see these memories.
- Different origins are refused, even with `--merge`: ADR 0003 treats those as forks.
- CLI only. No schema change and no new MCP tool.

## Assumptions
- ⚠ Refused while `OLD_PATH` still exists: that is a copy or a reused path, not a move.
- `OLD_PATH` is the repo's root folder (or a bare repo's git directory), not a subfolder.
- A merge keeps duplicate texts as separate entries; the count includes superseded ones.
- Running it again after success fails with "no project known", since the old path is gone.

## Touches
- `internal/project/project.go`, `internal/store/projects.go`, `internal/workspace/workspace.go`, `internal/cli/cli.go` (modify), and their tests
- `docs/architecture.md`, `docs/decisions/0003-budgeted-curated-memory.md`, `AGENTS.md` (modify)

## Risks
- A merge cannot be undone. A mistyped path that matches another missing project would mix the two.
