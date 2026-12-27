Status: done 2026-12-27

# Agent setup command
**Goal:** `inktrace setup claude|codex` registers the MCP server and adds the session-start digest hook, replacing the manual steps in `AGENTS.md`. Safe to run again.
**ADR:** none; related: [0003](../../decisions/0003-budgeted-curated-memory.md) (MCP first, two weeks of real use)

## Decisions
- New package `internal/setup` holds the logic; `cli` only parses and prints — hard rule in `AGENTS.md`.
- Register through the agents' own CLIs, not by editing `~/.claude.json` or `config.toml` — they own those formats, and no TOML dependency is needed.
- Claude: run `claude mcp add`; exit 1 with "already exists" on stderr or stdout means already registered (tested, 2.1.358).
- Codex: run `codex mcp get inktrace --json` first and add only if it fails with "No MCP server named" — `codex mcp add` rewrites the entry and drops `default_tools_approval_mode` (tested, 0.177.4).
- Hook file: Claude `settings.json` under `CLAUDE_CONFIG_DIR` or `~/.claude`; Codex `hooks.json` under `CODEX_HOME` or `~/.codex`.
- Merge keeps all other content and key order: walk objects with `json.Decoder` into ordered key/`json.RawMessage` pairs — a Go map would sort the user's keys. Indentation is normalized to 2 spaces.
- Write by temp file and rename in the target's folder, after resolving symlinks and keeping the mode — dotfiles are often symlinked.
- Order: check both binaries on `PATH`, compute the merge, register, write — a malformed hook file fails before anything changes.
- The hook runs bare `inktrace digest`, as documented — setup fails with the `go install` hint if `inktrace` is not on `PATH`.

## Assumptions
- ⚠ Setup never sets Codex's `default_tools_approval_mode`; it prints a note, since the setting also lets `forget` run without asking.
- A registered `inktrace` server is left alone even if its command differs.
- Any `SessionStart` command containing `inktrace digest` counts as the hook being present.
- No `--dry-run` and no `setup` for both agents at once.

## Touches
- `internal/setup/hooks.go`, `internal/setup/setup.go` and their tests (new)
- `internal/cli/cli.go`, `internal/cli/cli_test.go`, `AGENTS.md`, `docs/architecture.md` (modify)

## Risks
- "already exists" and "No MCP server named" are agent wording; if it changes, setup must fail showing the agent's output, never assume success.
- Codex ignores the new hook until it is trusted through `/hooks`, which is still untested; setup must print this.
