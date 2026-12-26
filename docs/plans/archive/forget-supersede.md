Status: done 2026-12-26

# Forget, superseding and similar-entry warnings

**Goal:** `inktrace forget ID` erases a memory; `remember --supersedes ID` replaces one; `remember` skips exact duplicates and lists similar entries.
**ADR:** `docs/decisions/0003-budgeted-curated-memory.md` (settled, no new ADR)

## Decisions
- `forget` erases the bytes too: `secure_delete` pragma, FTS5 `secure-delete`, then a WAL checkpoint. A probe with the current schema showed a plain `DELETE` leaves the text in the file, and this removes it.
- Duplicate means same project, kind and trimmed text, among current entries. Nothing is saved; the existing id is returned.
- Similar entries never block a save. To replace one afterwards, rerun the same text with `--supersedes ID`: the duplicate rule then links the old entry to the one already saved.
- Similar means at least half of the combined distinct words are shared (Jaccard >= 0.5), at most 3 shown as titles. FTS5 finds candidates; the core decides.
- An id from another project gives the same "not found" error as a missing id.

## Assumptions
- ⚠ `forget` deletes only the given id. Older entries it superseded stay hidden but stored until forgotten by id.
- ⚠ The 0.5 threshold is a first guess.
- One id per `forget`, written `12` or `'#12'`, with no confirmation prompt.
- Out of scope: `prune`, the 180-day purge, recall by id, MCP.

## Touches
- `internal/store/store.go`, `internal/memory/memory.go`, `internal/cli/cli.go` and their tests (modify)
- `AGENTS.md`, `docs/architecture.md`, `docs/decisions/0002-cli-first-then-mcp.md` (modify)

## Risks
- Another process reading during `forget` can block the checkpoint, leaving old bytes in the WAL until a later one. The delete itself still succeeds.
- Long texts make broad candidate queries, so only words of 4+ characters are used; very short memories may get no warning.
- Two processes saving the same text at once can both succeed. Harmless, so accepted.
