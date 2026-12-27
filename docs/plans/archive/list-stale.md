Status: done 2026-12-27
# List stale memories
**Goal:** `inktrace list --stale` prints only the memories marked "may be stale", each with its files and which of them changed, so a person can find and fix outdated ones.   **ADR:** [0003](../../decisions/0003-budgeted-curated-memory.md) (keeping memories useful)
## Decisions
- A flag on `list`, not a new command — same entries, order, scope and lack of a cap; it combines with `--kind`.
- Each entry is its `list` title plus the `files:` line of `recall --id` — `titleEntry` and `fileLine` already build both, so no new format.
- Plain `list` output does not change — one line per memory stays easy to scan and pipe.
- A deleted file shows as `(changed)`, as in `recall --id` — telling them apart would change `changed` and every other output.
- With nothing to show, stderr says `no stale memories found` and the exit code is 0 — "no memories found" would read as an empty project.
- CLI only, not in the usage log, and it does not record an unknown folder — as `list` today.
- It only reports. The README explains the three fixes: `remember --supersedes ID` if it is wrong, `forget ID` if it is useless, and saving the same text, kind and files again if it is still right (this already refreshes the hashes).
## Assumptions
- ⚠ Titles are enough to pick entries; `recall --id` gives the full text. Clearing a mark means retyping that text; if this proves tedious, a confirm command is a separate feature.
- Memories saved without files never appear, and neither do global ones, which cannot have files.
## Touches
- `internal/memory/memory.go`, `internal/workspace/workspace.go`, `internal/cli/cli.go` (modify), and their `_test.go` files
- `README.md`, `AGENTS.md`, `docs/architecture.md`, `docs/decisions/0003-budgeted-curated-memory.md` (modify)
## Risks
- Any edit to a file marks its memories, so a busy file can fill the list with memories that are still right.
- An empty list does not prove every memory is current: files that cannot be read are not counted as changed.
