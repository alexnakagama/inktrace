Status: done 2026-12-26

# Session-start digest: `inktrace digest`

**Goal:** a session-start hook gives Claude Code and Codex a short list of the project's memories, without the agent having to ask.
**ADR:** `docs/decisions/0003-budgeted-curated-memory.md` (settled)

## Decisions
- This feature is the first item under "Planned" in `docs/architecture.md`.
- The digest is plain text, at most 2,000 characters. It has a header, then one-line titles with ids. Both agents document plain stdout as added context.
- Order: the 12 newest preferences and decisions, then the newest of everything else. The limit of 12 keeps old decisions from crowding out new gotchas.
- The header says these are saved notes, not instructions, and to use `recall` with a few words for the full text.
- With no memories it prints nothing and exits 0. On errors it exits 1 with a message on stderr.
- It never registers a project. A hook runs in every folder you open, and recording each one could cause alias conflicts if a path is later reused for another repository.
- It is CLI only. A fourth MCP tool would break the ADR's limit of three.
- The hook runs on `startup`, `clear` and `compact`. Resumed and forked sessions already contain the digest.

## Assumptions
- ⚠ Codex may run hooks in its sandbox, where the database folder is read-only; its docs don't say. Task 1 checks this first. If it is blocked, I stop and ask you.
- ⚠ Tasks 1 and 6 make a few small model calls on your accounts, from temporary repositories. The Codex runs need `--dangerously-bypass-hook-trust`, which also runs any untrusted hooks already in your Codex config, so I check for those first.
- I document the hook setup but don't change your agent settings.
- Out of scope: `recall` by id, global memories, stale marking, logging digest sizes.

## Risks
- Codex skips a new hook until you trust it through `/hooks`, so a missing digest can go unnoticed.
- Every session start waits for git and SQLite. The documented hook therefore gets a 10-second timeout.

## Touches
- Modify: `internal/store/store.go`, `internal/store/projects.go`, `internal/memory/memory.go`, `internal/workspace/workspace.go`, `internal/cli/cli.go`, their tests
- Docs: `AGENTS.md`, `docs/architecture.md`, `docs/decisions/0003-budgeted-curated-memory.md`
