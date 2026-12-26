Status: done 2026-12-26

# Remember and recall (step 1)

**Goal:** `inktrace remember "text"` saves a memory and `inktrace recall "word"` finds it, only in the same project.
**ADR:** [0003](../../decisions/0003-budgeted-curated-memory.md)

## Decisions
- `modernc.org/sqlite` v1.64.0 is the only direct dependency; the CLI uses the standard `flag` package.
- Create the full 0003 memory columns now, even if unused — avoids an early migration.
- Core returns formatted, size-limited text — MCP can reuse it later.

## Assumptions
- ⚠ Database at `~/.local/share/inktrace/inktrace.db`; `INKTRACE_DB` overrides it, and tests always set their own path.
- Outside a git repo, the current folder is the project.
- Every memory is project-only and has kind `fact` unless `--kind` is given.

## Touches
- `internal/memory/`, `internal/store/`, `internal/project/`, `internal/cli/` (new)
- `cmd/inktrace/main.go`, `go.mod`, `AGENTS.md`, `docs/architecture.md` (modify); `go.sum` (new)

## Risks
- Search text can contain characters that FTS5 treats as syntax, so each word must be quoted.
- `max_page_count` applies per connection, so set it on every open.

## Later, one small plan each
- **Step 2:** `forget`, replacing old memories, duplicate warnings
- **Step 3:** connect Claude Code through MCP
- **Step 4:** automatic summary at session start
- **Step 5:** global memories, stale marking, cleanup, Codex instructions
