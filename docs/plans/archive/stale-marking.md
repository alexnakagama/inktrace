Status: done 2026-12-26
# Stale marking

**Goal:** a memory can name the files it is about. When one of them changes, recall and the digest show it as `[decision, may be stale]`.
**ADR:** `docs/decisions/0003-budgeted-curated-memory.md:103` (amended: content hash instead of commit)

## Decisions
- Store a SHA-256 of each file at save and compare it on read. A commit check marks files with uncommitted edits as stale from the start (tested).
- Agents name the files: `files` in MCP `remember`, repeatable `--file PATH` in the CLI. Nothing is guessed from the text.
- Saving the same text again with files updates the files on the existing project entry, which clears the mark. Without files, nothing changes.
- The mark appears in recall, recall by id, the digest and the similar-entries list. Only recall by id lists the files and says which changed.
- Global memories cannot have files: a path means nothing in another project.
- Paths are stored relative to the worktree root, so they survive clones, moves and `project link`.

## Assumptions
- ⚠ Limits: 5 files per memory, 1 MiB per file, 200 characters per path. Regular files inside the project only.
- ⚠ The check uses the current working tree, so another branch can show the mark.
- A deleted file counts as changed. One that exists but cannot be read does not.
- Relative paths start at the folder the command or MCP server runs in.
- `commit`, `agent` and `session` stay unfilled. Existing memories have no files, so they are never marked.
- A superseding entry does not inherit the old one's files.

## Touches
- `internal/memory/files.go`, `internal/memory/files_test.go` (new)
- `internal/memory/memory.go`, `internal/store/schema.sql`, `internal/store/store.go`, `internal/project/project.go`, `internal/workspace/workspace.go`, `internal/cli/cli.go`, `internal/mcp/mcp.go` (modify), and their tests
- `docs/architecture.md`, `docs/decisions/0003-budgeted-curated-memory.md`, `AGENTS.md` (modify)

## Risks
- Agents may not pass `files`; the tool description is the only nudge.
- Any edit marks the entry, even an unrelated one. Files that change often will be noisy.
- MCP definitions use 1,371 of 2,000 characters; the new text must fit in the rest.
