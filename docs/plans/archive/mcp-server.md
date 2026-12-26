Status: done 2026-12-26

# MCP server: remember, recall and forget over stdio

**Goal:** `inktrace mcp` serves the three existing operations to Claude Code and Codex, for the project of the session.
**ADR:** `docs/decisions/0003-budgeted-curated-memory.md` (settled)

## Decisions
- Test both agents first with a throwaway server. The result decides how the project is found.
- Official SDK `github.com/modelcontextprotocol/go-sdk` v1.9.1, as you chose. It brings several indirect modules.
- The project comes from the server's starting folder, if task 1 confirms it. MCP "roots" is rejected: the SDK marks it deprecated.
- Each tool call opens and closes the database, as each CLI command does, so a long session holds nothing open.
- New `internal/workspace` holds the setup now inside `cli.run`, so CLI and MCP share it.
- Tools return plain text only, with no structured output, to avoid sending each result twice.

## Assumptions
- ⚠ If either agent starts the server in the wrong folder, or shares one server between projects, work stops after task 1 and I ask you. The likely fallback is a required folder argument on each tool.
- Task 1 and task 6 make a few small model calls on your Claude and Codex accounts. They use per-run settings, not your saved agent config.
- Out of scope: digest, global memories, recall by id, filling the `agent` field, registering the server in your agents.

## Touches
- New: `internal/workspace/`, `internal/mcp/`
- Modify: `internal/cli/cli.go`, `internal/memory/memory.go`, their tests, `go.mod`, `go.sum`, docs

## Risks
- Codex's sandbox may also block writes from MCP servers; then its config must allow the database folder.
- Any stray print to stdout breaks the protocol.
