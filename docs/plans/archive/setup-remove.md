Status: done 2026-12-27
# setup --remove
**Goal:** `inktrace setup --remove claude|codex` undoes `inktrace setup`: it unregisters the MCP server and takes the digest hook out of the agent's hook file. Memories are untouched.
## Decisions
- A flag on `setup`, not a new command — it is the same agent, file and server, reversed.
- Unregister through the agent's CLI: `claude mcp remove --scope user inktrace`, `codex mcp remove inktrace` — the agent owns its config, as with adding.
- Output containing `No MCP server named` means "not there", whatever the exit code — tried 2026-12-27 in throwaway configs: Claude Code exits 1, Codex exits 0. Any other failure is an error that shows the output.
- Remove every hook that `addHook` counts as present (command contains `inktrace digest`), in any `SessionStart` group — otherwise `doctor` would still report a hook.
- After removing a hook, drop what it leaves empty: its group, then `SessionStart`, then `hooks`. Containers that were already empty stay when nothing is removed. The file itself is never deleted; it may end as `{}`.
- Same order as `Run`: check the hook file, call the agent's CLI, write the file. A malformed file fails before anything changes.
- The agent must be on `PATH`; `inktrace` need not be.
- Running it again is safe and reports "not there".
## Assumptions
- ⚠ A user's compound command such as `foo; inktrace digest` is removed whole, `foo` included. The docs say so.
- ⚠ Removing Codex's entry also drops settings added under it, such as `default_tools_approval_mode`. The docs say so.
- Claude Code servers registered by hand in local or project scope stay: `setup` only adds to user scope.
- No confirmation prompt and no `--dry-run`: `setup` restores everything except the two ⚠ cases.
## Touches
- `internal/setup/hooks.go`, `internal/setup/setup.go`, `internal/cli/cli.go` (modify), with their tests
- `README.md`, `AGENTS.md`, `docs/architecture.md` (modify)
## Risks
- `No MCP server named` is the agents' wording. If it changes, Claude Code gives an error, but Codex would report "removed" when nothing was there.
- Whether Codex keeps its trust record for a removed hook was not checked.
