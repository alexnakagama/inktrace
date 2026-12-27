# Tasks: doctor
Status: not started

- [ ] 1. Add the agent and binary checks to `setup`
  - edit: `internal/setup/check.go` (new), `internal/setup/check_test.go` (new), `internal/setup/setup.go` | read: `internal/setup/setup.go:24-112`, `internal/setup/hooks.go:24-76`, `internal/setup/setup_test.go:12-71`
  - also edit: `internal/setup/setup_test.go:14-22`, so `fakeClaude` answers `mcp get` without creating `claude-added`
  - contract: `var Agents = []string{"claude", "codex"}` — fixed report order
  - contract: `type Status struct { Installed, Registered, Hooked bool; HookFile string }`
  - contract: `Check(ctx context.Context, agent string) (Status, error)` — writes nothing; not on `PATH` gives zero `Status`, nil; server and hook errors are joined, and both checks always run; unknown agent gives `ErrUnknownAgent`
  - contract: `Binary(ctx context.Context) (path, version string, err error)` — runs `inktrace version` from `PATH`, trims the `inktrace ` prefix; failure or empty output is an error
  - contract: extract `(agentConfig) hookPath() (string, error)` from `setup.go:51-59`, shared with `Run`; `Hooked` is `!changed` from `addHook`
  - contract: each command run by a check gets a 20 s timeout and a `WaitDelay`, since a grandchild can hold the output pipe open
  - done: `go test ./internal/setup`

- [ ] 2. Add the database and project check to `workspace`
  - edit: `internal/workspace/workspace.go`, `internal/workspace/workspace_test.go` | read: `internal/workspace/workspace.go:42-57,213-232,283-292`, `internal/workspace/workspace_test.go:17-37,98-114`
  - contract: `type Status struct { Database string; DatabaseErr error; Project string; Known bool; ProjectErr error }`
  - contract: `Check(ctx context.Context, dir string) Status` — `Project` is `project.Root(aliases)`, or `dir` when that is empty; `Known` is `FindProject` != 0; with a `DatabaseErr` the project is still detected, `Known` stays false
  - test: unknown folder leaves 0 rows in `projects`; conflicting aliases give `ProjectErr`; a directory as `INKTRACE_DB` gives `DatabaseErr`
  - done: `go test ./internal/workspace -run TestCheck`

--- session cut: setup, workspace -> cli ---

- [ ] 3. Add the `doctor` command (after: 1, 2)
  - edit: `internal/cli/cli.go`, `internal/cli/cli_test.go` | read: `internal/cli/cli.go:20-222`, `internal/cli/cli_test.go:18-38,408-511`
  - contract: no flags or arguments; add to the `usage` text, the command switch (`:101`), the no-arguments case (`:118`) and the dispatch (`:160`)
  - contract: one line per check, starting `ok`, `note` or `problem`; a `note` or `problem` ends with what to do:
    ```
    ok       inktrace: /home/me/.local/bin/inktrace (v0.1.1)
    ok       database: /home/me/.local/share/inktrace/inktrace.db
    ok       project: /home/me/api
    ok       claude: MCP server and session-start hook
    note     codex: not connected; to use it, run `inktrace setup codex`
    ```
  - contract: an unknown project is `ok`, with "no memories yet"; a half-connected agent is `problem` naming the missing half and `inktrace setup AGENT`; connected Codex adds a `note` about `/hooks`
  - contract: any `problem` returns a sentinel error handled like `errSkipped` (`:183`): exit 1, nothing on stderr
  - test: fake `claude`, `codex` and `inktrace` in a folder that is the whole `PATH`, plus a symlink to the real `git`, which `project.Detect` runs; cover all ok, half-connected, none connected, malformed hook file; add `doctor here` and `doctor --global` to `TestErrors`
  - done: `go test ./internal/cli -run 'TestDoctor|TestErrors'`

- [ ] 4. Try it for real and run the full checks (after: 3)
  - contract: `go run ./cmd/inktrace doctor` with the real agents, `INKTRACE_DB` set to a scratch file; hook files unchanged afterwards
  - done: `make verify`

## Fresh session
- [ ] 5. Document `doctor`
  - edit: `README.md` (after `:88`), `AGENTS.md` (status text and "Connecting agents"), `docs/architecture.md` (package table, data flow list, and the "every command … except" list)
  - contract: include the `PATH` limit and that Codex's hook trust is not checked
  - done: `grep -n 'doctor' README.md AGENTS.md docs/architecture.md`
