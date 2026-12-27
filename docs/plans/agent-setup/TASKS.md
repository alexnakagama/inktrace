# Tasks: agent setup command
Status: not started

- [ ] 1. Merge the digest hook into a hooks JSON document
  - edit: `internal/setup/hooks.go` (new), `internal/setup/hooks_test.go` (new) | read: `AGENTS.md:66-91`
  - contract: `addHook(doc []byte) (out []byte, changed bool, err error)` — empty input gives a new document
  - contract: appends the group (matcher `startup|clear|compact`, timeout 10) to `hooks.SessionStart`; key order, other groups and `<>&` survive
  - contract: hook present → `changed` false; invalid JSON, trailing data or wrong types → error
  - done: `go test ./internal/setup -run TestAddHook`
- [ ] 2. Write a config file atomically
  - edit: `internal/setup/hooks.go`, `internal/setup/hooks_test.go` | read: `internal/store/store.go:105-130`
  - contract: `writeFile(path string, data []byte) error` — follows symlinks, keeps mode; new file 0600, folder 0700
  - done: `go test ./internal/setup -run TestWriteFile`
- [ ] 3. Register the server and install the hook (after: 1, 2)
  - edit: `internal/setup/setup.go` (new), `internal/setup/setup_test.go` (new) | read: `internal/project/project.go:151-181`
  - contract: `type Result struct { Registered, HookAdded bool; HookFile string }` — false means already there
  - contract: `Run(ctx context.Context, agent string) (Result, error)` — agent `claude` or `codex`; else `ErrUnknownAgent`
  - contract: runs `claude mcp add --scope user inktrace -- inktrace mcp`, or `codex mcp get inktrace --json` then `codex mcp add inktrace -- inktrace mcp`
  - contract: other agent failures return its output; if writing the hook fails after registering, the error says so
  - tests: fake `claude`, `codex` and `inktrace` scripts in a temp dir as the whole `PATH`, logging args; set `HOME`, `CLAUDE_CONFIG_DIR`, `CODEX_HOME`. Cover first run, second run, missing binary, malformed file (agent not called)
  - done: `go test ./internal/setup`

--- session cut: setup -> cli ---

- [ ] 4. Add the `setup` command (after: 3)
  - edit: `internal/cli/cli.go`, `internal/cli/cli_test.go` | read: `internal/cli/cli.go:18-159`, `internal/cli/cli_test.go:12-30`, `internal/cli/cli_test.go:357-420`
  - contract: `inktrace setup claude|codex`; no or unknown agent → `exitUsage`; opens no database
  - contract: stdout says, for server and hook, added or already there, with the hook file's path; Codex also gets the `/hooks` trust and approval-mode notes
  - tests: extend `isolate` to clear `CLAUDE_CONFIG_DIR` and `CODEX_HOME`; `TestErrors` rows; one `TestSetup` with a fake agent
  - done: `go test ./internal/cli -run 'TestSetup|TestErrors'`
- [ ] 5. Try it with the real agent CLIs in throwaway config folders (after: 4)
  - contract: `make build`, put `bin/` on `PATH`, point `CLAUDE_CONFIG_DIR` and `CODEX_HOME` at new empty scratch folders; never the real ones
  - contract: run each setup twice; before Codex's second run add `default_tools_approval_mode = "approve"` and check it survives
  - done: `claude mcp get inktrace` and `codex mcp get inktrace --json` both exit 0, and each hook file holds one digest hook

## Fresh session
- [ ] 6. Update the docs from `git diff` + `PLAN.md`
  - edit: `AGENTS.md`, `docs/architecture.md` | read: `AGENTS.md:7-28`, `AGENTS.md:47-91`, `docs/architecture.md:17-36`, `docs/architecture.md:166-205`
  - contract: `setup` becomes the main path, manual steps stay as the fallback; correct "have not been run here" to what task 5 showed; add the `internal/setup` row; list `setup` among commands that skip the project
  - done: `make verify`
