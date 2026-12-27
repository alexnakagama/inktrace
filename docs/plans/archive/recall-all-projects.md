Status: done 2026-12-26

# Recall across all projects

**Goal:** `inktrace recall --all-projects "words"` searches the memories of every
project, each result labelled with its project.
**ADR:** [0003](../../decisions/0003-budgeted-curated-memory.md) ("Other projects need an explicit `--all-projects`")

## Decisions
- CLI only. The MCP `recall` tool and its definition do not change.
- Separate core and store methods, not a switch on `Recall`, so the existing
  project filter gains no way to be turned off.
- Works from any folder, like `prune`: it does not detect or record the current
  project.
- Label: `#3 [gotcha, /home/me/api] text`. Global entries keep `global`. The
  current project gets its path too.
- The name is the project's most recently recorded path, else its git directory,
  else its `origin`. Whitespace is collapsed, and only the last 80 characters are
  kept, so a long path cannot use up the output.
- `--all-projects --id N` also works; otherwise a title cut by the 3,000-character
  limit could not be opened from here.
- Same limits as `recall`: 50 matches, 3,000 characters, best matches first across
  all projects.

## Assumptions
- ⚠ No "may be stale" mark in this mode, even for the current project: a project
  can have several clones, so the right files are unclear. The help text says so.
- `forget` stays limited to the current project and global memories.

## Touches
- `internal/store/store.go`, `internal/memory/memory.go`,
  `internal/workspace/workspace.go`, `internal/cli/cli.go` and the tests of
  `store`, `memory` and `cli` (modify)
- `AGENTS.md`, `docs/architecture.md`, `docs/decisions/0003-*.md` (modify)
