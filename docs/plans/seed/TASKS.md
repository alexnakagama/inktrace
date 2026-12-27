# Tasks: seed
Status: not started

- [ ] 1. Write the seed text
  - edit: `internal/memory/seed.go` (new), `internal/memory/seed_test.go` (new) | read: `internal/memory/memory.go:18-26`, `internal/memory/memory.go:59-71`
  - contract: `const MaxSeedChars = 2000`; `const SeedText string` — the six points of `PLAN.md`, ends in one newline
  - test: at most `MaxSeedChars` characters (runes); names `remember`, `recall`, `CLAUDE.md`, `AGENTS.md`, `inktrace setup`
  - done: `go test ./internal/memory -run TestSeed`
- [ ] 2. Add the `seed` command
  - edit: `internal/cli/cli.go`, `internal/cli/cli_test.go` | read: `internal/cli/cli.go:28-41`, `internal/cli/cli.go:102`, `internal/cli/cli.go:118-124`, `internal/cli/cli.go:158-180`, `internal/cli/cli_test.go:19-39`
  - contract: `inktrace seed` writes `memory.SeedText` to stdout, exit 0; any argument is exit 2, "seed takes no arguments"
  - contract: usage line `inktrace seed    print instructions for an agent to fill this project's memory`
  - test: also that no file exists at `INKTRACE_DB` afterwards
  - done: `go test ./internal/cli -run TestSeed`
- [ ] 3. Let `remember` save what the docs show when asked
  - edit: `internal/mcp/mcp.go` | read: `internal/mcp/mcp.go:36-39`
  - contract: "Skip what the code, docs or git already show, unless asked to save it."; all tool definitions stay within `MaxToolChars`
  - done: `go test ./internal/mcp`

--- session cut: code -> trial ---

- [ ] 4. Try it with Claude Code on a scratch clone of this repo (after: 2, 3)
  - edit: `internal/memory/seed.go`, only if the wording fails
  - setup: `make build`; clone into the scratchpad; `claude -p` there with the new `bin` first on `PATH`, and `--strict-mcp-config` with an `inktrace mcp` server whose `env` sets `INKTRACE_DB` to a scratch file. Allow only reading, git log, `inktrace seed` and the inktrace tools
  - contract: prompt is "Run `inktrace seed` and follow it"; run it twice on the same database
  - pass: run 1 saves 5 to 15, none global or secret, and at most 2 that only repeat `CLAUDE.md`/`AGENTS.md`; run 2 adds no repeats
  - done: `INKTRACE_DB=<scratch file> bin/inktrace list`, run in the clone, shows it; show the user the list and the counts

## Fresh session
- [ ] 5. Document it (after: 4)
  - edit: `README.md` (after "Connect your agents", before "Usage"), `AGENTS.md` (Status), `docs/architecture.md` (CLI package row, the command list under "Data flow", a **seed** entry, and the trial's date, version and counts under "Agents")
  - contract: say that it only prints text, that the agent spends tokens reading, and that Codex was not tried
  - done: `make verify`
