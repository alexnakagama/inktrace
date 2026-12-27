Status: done 2026-12-26

# Recall by id

**Goal:** open one memory in full by its id, from the CLI and MCP. The digest and
long recalls show cut titles with ids that can't be opened today.
**ADR:** [0003](../../decisions/0003-budgeted-curated-memory.md) ("`recall` with an id fetches a full entry")

## Decisions
- CLI: `inktrace recall --id 12` (or `--id '#12'`). A bare `recall 12` stays a word
  search, because 12 can be a real search term.
- MCP: `recall` gets an optional `id`, and `query` becomes optional. Exactly one
  must be given. No fourth tool, as 0003 requires.
- Same scope as search: this project plus global. Another project's id gives the
  same "not found" as a missing one.
- The digest header tells agents to call recall with the id, instead of "a few of
  its words".

## Assumptions
- ⚠ A superseded memory is "not found" by id, as in search. The alternative is to
  show it, marked with its replacement.
- Output is the normal full entry. Agent, session, commit and files are left out
  because nothing fills them yet.

## Touches
- `internal/store/store.go`, `internal/memory/memory.go`,
  `internal/workspace/workspace.go`, `internal/cli/cli.go`, `internal/mcp/mcp.go`
  and their tests (modify)
- `docs/architecture.md` (modify)
