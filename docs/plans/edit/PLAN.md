# Edit a memory's details
**Goal:** `inktrace edit [--kind KIND] [--file PATH]... [--no-files] [--global] ID` changes the kind, files or scope of a current memory without saving a replacement.   **ADR:** [0003](../../decisions/0003-budgeted-curated-memory.md), [0004](../../decisions/0004-export-format.md)
## Decisions
- Never changes the text: a changed text still goes through `--supersedes`. The output shows old and new values, so nothing is overwritten silently.
- CLI only — MCP keeps three tools (0003).
- Scope goes from project to global only (chosen by the user) — demoting would hide it from other projects and could leave their superseded entries linked across projects.
- Import keeps the local version of a known `uid` (chosen by the user) — no schema or export change; edits do not reach a database that already has the memory.
- `--file` replaces the whole list, as saving the same text again does; paths start at the current folder. New hashes also clear "may be stale".
- Without `--file` or `--no-files` the stored hashes are kept — changing the kind must not clear a stale mark.
- `--global` on a memory with files fails unless `--no-files` is given — dropping files should be explicit. It also clears the commit, as a global save does.
- An edit that would duplicate another current memory fails and names its id. Checked only when kind or scope changes: a project memory may already share its text with a global one.
- A global memory's kind can be edited from any project, as `forget` can erase it.
- One new store method writes all fields in one `UPDATE`; `SetFiles` stays as it is.
- Date, agent and session stay, and the usage log gets no row, as with `confirm`.
## Assumptions
- Flags go before the ID, as in the other commands; `edit 12 --kind fact` is a usage error.
- Editing to the values it already has succeeds and prints `#12 unchanged`.
- A superseded memory, or one of another project, is "not found".
- Without any flag, `edit` is a usage error (exit code as for the others).
## Touches
- `internal/store/store.go`, `internal/memory/memory.go`, `internal/workspace/workspace.go`, `internal/cli/cli.go` (modify), and their tests
- `README.md`, `AGENTS.md`, `docs/architecture.md`, decisions 0003 and 0004 (modify)
## Risks
- The duplicate check and the read of the old values run before the `UPDATE`, not in one transaction. A save or `confirm` at the same moment can slip in between; `Remember` has the same gap.
- After `--global`, going back means saving the text again in the project and forgetting the global one.
