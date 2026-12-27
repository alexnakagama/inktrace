Status: done 2026-12-27

# Confirm a memory
**Goal:** `inktrace confirm ID` clears "may be stale" on a memory that is still right, without retyping its text, kind and files.   **ADR:** [0003](../../decisions/0003-budgeted-curated-memory.md) (keeping memories useful)
## Decisions
- Hash the entry's stored paths again and write them with the existing `Store.SetFiles` — the refresh saving the same text already does; no schema or store change.
- Stored paths are resolved from the project root, not the current folder — `Service.hash` uses `s.dir`, which would break `confirm` in a subfolder.
- If any file is gone or unreadable, fail and change nothing — a deleted file usually means the memory needs new files. Saving the same text with the files that remain still works.
- A memory without files, global ones included, is an error — it is never marked, so "confirmed" would claim something that was not recorded.
- Confirming an unmarked memory succeeds — the result is the same, and scripts need no check first.
- Only the hashes change: the date, agent, session and commit still describe the original save.
- One id per call, `12` or `#12`, as `forget` — each confirmation should follow reading that memory.
- CLI only — MCP keeps three tools; an agent can already clear the mark by saving again.
## Assumptions
- ⚠ Nothing records when or by whom a memory was confirmed.
- ⚠ It prints only `confirmed #ID`, not the text; `list --stale` and `recall --id` come first.
- Another project's id and a superseded id are "not found", as in `recall --id`.
- Not in the usage log, like other CLI-only commands.
## Touches
- `internal/memory/memory.go`, `internal/workspace/workspace.go`, `internal/cli/cli.go` (modify), and their `_test.go` files
- `README.md`, `AGENTS.md`, `docs/architecture.md`, `docs/decisions/0003-budgeted-curated-memory.md` (modify)
## Risks
- Confirming without rereading hides a memory that really is outdated until a file changes again.
- It hashes the current working tree, so confirming on one branch can leave the mark on another.
