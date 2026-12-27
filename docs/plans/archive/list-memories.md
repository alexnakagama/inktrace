Status: done 2026-12-27
# List memories
**Goal:** `inktrace list [--kind KIND]` prints every current memory of the project plus the global ones as one-line titles, so a person can review and clean them up without search words.
**ADR:** [0003](../../decisions/0003-budgeted-curated-memory.md) (project isolation, token budget)

## Decisions
- One-line titles from the existing `titleEntry`, with the "global" and "may be stale" labels — chosen by the user; full text stays in `recall --id`.
- No superseded entries — chosen by the user; so `store.Recent` is reused and the store does not change.
- No cap and no "N more" line: a review must show everything, and output can be piped to `less`.
- CLI only — an uncapped list has no place in an agent's context, and MCP is fixed at three tools.
- Newest first, project and global mixed, as `Recent` returns them.
- Like `digest`, an unknown folder is not recorded and shows the global memories only — listing should not write.
- Not in the usage log: people run it, as with CLI recalls.
- An empty result prints `no memories found` to stderr and exits 0, through the existing `writeFound`.

## Assumptions
- `--kind` takes one kind; an unknown one fails with the same message as `remember` (exit 1).
- No `--global` or `--all-projects` filter, count or dates in this version.
- ⚠ An agent with shell access can run it and get uncapped output; neither the digest nor the MCP tools mention it.

## Touches
- `internal/memory/memory.go`, `internal/workspace/workspace.go`, `internal/cli/cli.go` (modify), and their `_test.go` files
- `AGENTS.md`, `docs/architecture.md`, `docs/decisions/0003-budgeted-curated-memory.md` (modify)

## Risks
- The stale mark hashes up to 5 files of 1 MiB per memory, so a project with many file-linked memories lists slowly. Not measured.
- Terminal control characters in saved text are printed as they are, as `recall` and `digest` already do. Not fixed here.
