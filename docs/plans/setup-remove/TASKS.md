# Tasks: setup --remove
Status: not started

- [ ] 1. Add `removeHook`, the reverse of `addHook`
  - edit: `internal/setup/hooks.go`, `internal/setup/hooks_test.go` | read: `internal/setup/hooks.go:15-152`, `internal/setup/hooks_test.go:15-105`
  - contract: `removeHook(doc []byte) (out []byte, changed bool, err error)` — no digest hook, or an empty doc: `doc` itself, false
  - contract: rejects the same shapes as `addHook`; share its parsing and the `inktrace digest` match instead of copying them
  - contract: `unset(object []member, key string) []member` — drops all duplicates of `key`, or an earlier one resurfaces
  - contract: other hooks in the group, other groups, unknown keys and key order survive; same 2-space output as `addHook`
  - test: `addHook` then `removeHook` on a 2-space document without `hooks` gives the original; shared group; two digest hooks; already-empty containers
  - done: `go test ./internal/setup -run 'TestRemoveHook|TestAddHook' -count=1`
- [ ] 2. Add `Remove`
  - edit: `internal/setup/setup.go`, `internal/setup/setup_test.go` | read: `internal/setup/setup.go:14-124`, `internal/setup/setup_test.go:11-215`
  - contract: `type Removal struct { Unregistered, HookRemoved bool; HookFile string }` — false means it was not there
  - contract: `Remove(ctx context.Context, agent string) (Removal, error)` — unknown agent: `ErrUnknownAgent`; no hook file: not an error, none created
  - contract: `agentConfig` gains the removal argv; check for `No MCP server named` before looking at the exit code
  - contract: a failed write returns `the MCP server is removed, but the hook was not: %w`
  - test: the fakes gain `remove`, with Claude's exit 1 and Codex's exit 0 when absent; second run; no `inktrace` on PATH; malformed file makes no agent call; agent failure leaves the hook file as it was
  - done: `go test ./internal/setup -count=1`

--- session cut: setup -> cli ---

- [ ] 3. Add the `--remove` flag (after: 2)
  - edit: `internal/cli/cli.go`, `internal/cli/cli_test.go` | read: `internal/cli/cli.go:21-55,113-157,200-256`, `internal/cli/cli_test.go:570-580,708-732`
  - contract: `setup` leaves the shared no-flags case at `cli.go:125`; `flags.BoolVar(&remove, "remove", false, "")`
  - contract: prints `MCP server: removed|not there`, then `session-start hook: removed from|not in PATH`; no `codexNotes`
  - contract: the argument error becomes `setup takes one agent, claude or codex, after any flags`; `setup claude --remove` hits it, exit 2
  - contract: usage gains `inktrace setup --remove claude|codex`; opens no database
  - done: `go test ./internal/cli -run 'TestSetup|TestErrors|TestDoctor' -count=1`
- [ ] 4. Try it with the real CLIs, with `CLAUDE_CONFIG_DIR` and `CODEX_HOME` set to throwaway folders and a fresh build first on `PATH`
  - contract: for each agent: `setup`, `setup --remove` twice, then `doctor` shows it as not connected; never the user's real config
  - done: the second removal prints `not there` and `not in`

## Fresh session
- [ ] 5. Update the docs from `git diff` and `PLAN.md`
  - edit: `README.md`, `AGENTS.md`, `docs/architecture.md` | read: `README.md:73-92`, `AGENTS.md:20-30,66-90`, `docs/architecture.md:29-41,202-210`
  - contract: cover the command, that memories stay, and both ⚠ assumptions; no ADR needed
  - done: `grep -n -e '--remove' README.md AGENTS.md docs/architecture.md` hits all three, and `make verify` passes
