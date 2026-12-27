Status: done 2026-12-27
# doctor
**Goal:** `inktrace doctor` says whether the binary, database, project and each agent's connection work, and what to run if not. It repairs nothing.   **ADR:** none needed; CLI only, like `setup` ([0003](../../decisions/0003-budgeted-curated-memory.md) keeps three MCP tools)
## Decisions
- Agent checks go in `internal/setup`, database and project checks in `internal/workspace`; `cli` only prints — `setup` opens no database today, and that stays true.
- Every check runs even if an earlier one fails — one run shows everything.
- An agent that is not on `PATH`, or has neither server nor hook, is "not connected", not a problem — having Codex installed does not mean using inktrace with it. Only one of the two is a problem. No connected agent at all is also a problem.
- The report goes to stdout; exit 1 if there is any problem, else 0 — usable in scripts.
- Run the `inktrace` found on `PATH` with `version` — agents run that one, which may be missing, broken or older than the one running doctor. A different version is a note, not a problem.
- Ask `claude mcp get` / `codex mcp get --json` only whether the server exists; ignore Claude's `Status:` line — in an untrusted folder it says "Not checked", with exit 0 (tried 2026-12-27).
- The Codex hook always gets the "trust it with /hooks" note — no known way to read the trust state.
- Find the project with `FindProject`, so doctor does not record an unknown folder, like `digest`.
## Assumptions
- Opening the database is the write check: `store.Open` opens it read-write and migrates in an immediate transaction. It creates a missing database, as `digest` does.
- No `--json`, `--fix` or agent argument in this version.
## Touches
- `internal/setup/setup.go` (modify), `internal/setup/check.go` (new), `internal/setup/check_test.go` (new), `internal/setup/setup_test.go` (modify)
- `internal/workspace/workspace.go`, `internal/cli/cli.go` and their tests (modify)
- `README.md`, `AGENTS.md`, `docs/architecture.md` (modify)
## Risks
- `claude mcp get` starts the server for its health check, so it can be slow or hang: hence the timeout.
- Doctor sees the terminal's `PATH`; an agent started from a desktop launcher may have another. Say so in the docs.
- The not-found texts ("No MCP server named", same in both CLIs today) can change. An unrecognized failure must be shown as an error, never as "not registered".
