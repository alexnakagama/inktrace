Status: done 2026-12-27
# Save tracking
**Goal:** `inktrace usage` also shows how many memories agents saved, next to how many digests ran, so we can judge whether agents save unprompted.   **ADR:** `docs/decisions/0003-budgeted-curated-memory.md` ("Revisit if: agents rarely save unprompted")
## Decisions
- Three new usage paths: `save`, `save, duplicate` and `save, superseding`, each row with `Chars` and `Cut` 0 — the outcome is enough; no schema change.
- A save that adds nothing is a duplicate, even if it also superseded another entry — otherwise one save would need two rows.
- A digest with no memories is logged with 0 chars and counted as "without memories" — this reverses the usage-log plan, which skipped it. Without it, "agents never save" looks like "inktrace never ran".
- Empty digests stay out of median, p90 and max, as empty recalls do — the size statistics keep their meaning.
- Only MCP saves are logged, not CLI ones — `mcp.addTool` already turns logging on for every tool, so no wiring changes.
- Logged after the save has succeeded; a logging error is dropped as today, so it can never fail a save.
- Output says "digest", not "session" — the hook also fires on `clear` and `compact`, and people can run it by hand.
- No session id in the log — it would show how many sessions saved, but break the "no session stored" promise.
## Assumptions
- ⚠ All projects are counted together, as in the rest of `usage`. Folders where nothing is worth saving lower the ratio.
- Failed saves (too long, unknown kind, database full) are not logged, like failed recalls.
- `forget` leaves the save's row: it holds only a time and an outcome.
## Touches
- `internal/memory/usage.go`, `internal/memory/memory.go` (modify), and tests in `internal/memory`, `internal/mcp`, `internal/cli`
- Comment only: `internal/store/schema.sql`
- `docs/architecture.md`, `docs/decisions/0003-budgeted-curated-memory.md`, `AGENTS.md`, `README.md` if it describes `usage`
## Risks
- One `inktrace seed` run adds 5 to 15 saves at once, and saves the user asked for look like unprompted ones. The numbers are a hint, not a save rate.
- Earlier empty digests were never logged, so counts from before the upgrade are too low for up to 90 days.
