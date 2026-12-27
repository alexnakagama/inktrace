Status: done 2026-12-27
# Usage size log
**Goal:** record how large each digest and agent recall was, and summarize it with `inktrace usage`, so the caps can be judged after two weeks of real use.
**ADR:** [0003](../../decisions/0003-budgeted-curated-memory.md) ("Unverified": log digest and recall sizes)

## Decisions
- New `usage` table (time, path, chars, cut) — `CREATE TABLE IF NOT EXISTS` is the whole migration; older binaries ignore it.
- `cut` counts entries a cap hid or shortened: omitted from the digest; title-only or omitted in recall — size alone cannot show that 2,000 is too small.
- No query, memory text or id, project, agent or session is stored — sizes answer the question, and `forget` has nothing extra to erase.
- Logged: `inktrace digest` and MCP `recall` (search and by id). Not CLI recalls or `--all-projects` — people run those, and they cost agents no tokens.
- A search that finds nothing is logged with 0 chars — supports the ADR's "misses" check. An empty digest is not: it costs nothing and would come from every folder without memories.
- Logging is opt-in on the core (`WithUsageLog`), so existing core callers and tests keep their behavior.
- Logging never fails or noticeably delays a digest or recall: errors are dropped, and it gives up after 500 ms.
- Rows older than 90 days are deleted in the same transaction as each insert.
- The core computes median, p90 and max in Go; the store only returns rows.

## Assumptions
- Always on, with no setting to disable it: it is local and holds no text.
- The summary covers all projects together and works outside a project, like `prune`.
- ⚠ Running `inktrace digest` by hand counts as a session; it cannot be told apart from the hook.
- `cut` is a lower bound: the store returns at most 50 search results and 200 digest candidates per query.
- A failed recall (bad id, not found, empty query) is not logged.

## Touches
- `internal/memory/usage.go`, `internal/store/usage.go` and their `_test.go` files (new)
- `internal/store/schema.sql`, `internal/memory/memory.go`, `internal/workspace/workspace.go`, `internal/mcp/mcp.go`, `internal/cli/cli.go` (modify), and their tests
- `docs/architecture.md`, `docs/decisions/0003-budgeted-curated-memory.md`, `AGENTS.md` (modify)

## Risks
- ⚠ Unverified: that a context deadline interrupts the driver while it waits on `busy_timeout` (5 s). The example hook timeout is 10 s, and opening the database can already wait 5 s. Task 1 tests it; if it fails, lower `busy_timeout` around the insert and restore it.
- Digest and recall now write a row each, so parallel sessions contend for the write lock a little more.
- "Nothing found" does not mean a miss: the memory may never have existed. The ADR's 1-in-5 threshold still needs a manual look.
