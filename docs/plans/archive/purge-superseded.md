Status: done 2026-12-26
# Purge superseded entries

**Goal:** erase entries 180 days after they are superseded, and add `inktrace prune` to free space on demand.
**ADR:** `docs/decisions/0003-budgeted-curated-memory.md:107-112`

## Decisions
- New nullable column `superseded_at` (unix seconds): `created_at` can't tell when an entry was replaced.
- The automatic purge runs in `Remember`, just before a new entry is saved. Reads and `digest` never purge.
- `inktrace prune` erases every superseded entry of any age, in all projects. `--dry-run` only counts them.
- `prune` works outside a project and is CLI only; MCP keeps its three tools.
- No `VACUUM`: freed pages are reused under the cap, but the file does not shrink.

## Assumptions
- ⚠ Entries already superseded get the upgrade time as `superseded_at`, so their 180 days start then.
- If the automatic purge fails, `remember` fails too and saves nothing.
- Entries superseded by an older binary after the upgrade have no date: only `prune` erases them.

## Touches
- `internal/store/schema.sql`, `internal/store/store.go`, `internal/memory/memory.go` (modify)
- `internal/workspace/workspace.go`, `internal/cli/cli.go` (modify)
- Tests beside each package; `AGENTS.md`, `docs/architecture.md`, ADR 0003 (modify)

## Risks
- A database already at its cap may have no page left for the new index, so opening it after the upgrade would fail. Unlikely this early; not handled.
- A very large prune is one transaction, so the WAL can briefly grow well past its 4 MB limit.
