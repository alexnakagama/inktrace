Status: done 2026-12-27
# Provenance
**Goal:** record which agent, session and commit saved each memory, and show it when one memory is recalled by id.
**ADR:** [0003](../../decisions/0003-budgeted-curated-memory.md) ("Session, commit and file details appear only on request")

## Measured (2026-12-26, throwaway MCP server, `claude -p` 2.1.358 and `codex exec` 0.177.4)
| | Claude Code | Codex |
| --- | --- | --- |
| `clientInfo.name` | `claude-code` | `codex-mcp-client` |
| Session id | env `CLAUDE_CODE_SESSION_ID` of the server | `_meta.threadId` of each call (a string) |

## Decisions
- No schema change: columns, `Memory` fields, insert and scan already handle all three.
- Agent is the raw `clientInfo.name`, not mapped or asked of the model — no extra tool text or tokens.
- Session is `_meta.threadId`, else the env variable, which is read only when the client is `claude-code` — another agent started from Claude's shell could inherit it.
- Commit is `HEAD` at save, stored in full and shown as 12 characters. Global memories get none, as with files.
- Provenance never blocks a save: whatever is missing or fails stays empty.
- Client values are untrusted: the core puts them on one line and cuts them to 64 characters.
- Shown only by recall by id, `--all-projects --id` included; search, digest and similar entries stay as they are.
- `Workspace.SetSource` rather than more `Remember` parameters — no caller changes.

## Assumptions
- ⚠ CLI saves record the commit only; no agent is guessed from the environment.
- Saving a duplicate, with or without files, keeps the original provenance. A superseding entry gets its own.
- Memories saved before this show no provenance line; nothing is backfilled.

## Touches
- `internal/memory/memory.go`, `internal/project/project.go`, `internal/workspace/workspace.go`, `internal/mcp/mcp.go` (modify), and their tests
- `docs/architecture.md`, `docs/decisions/0003-budgeted-curated-memory.md`, `AGENTS.md` (modify)

## Risks
- Claude's env is fixed when the server starts, so after `/clear` or a resume the session id may be the old one. Not tested; document it.
- `threadId` in `_meta` is not part of the MCP standard; if Codex drops it, the session is silently empty.
- `HEAD` does not include uncommitted edits, so the label says "at commit", not "in commit".
