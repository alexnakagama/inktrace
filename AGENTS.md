# inktrace

A local-first memory layer that lets different AI coding agents share what they
learn about a project.

**Status:** early. The CLI and the MCP server (`inktrace mcp`) offer `remember`,
`recall` and `forget` for the current project, with superseding and similar-entry
warnings. The session-start digest and global memories are planned, not
implemented.

## Stack

- Go (version in `go.mod`)
- SQLite through `modernc.org/sqlite` (pure Go, no cgo)
- MCP through the official `github.com/modelcontextprotocol/go-sdk`

## Commands

| Task | Command |
| --- | --- |
| Install dependencies | `go mod download` |
| Run in development | `go run ./cmd/inktrace` |
| Build to `bin/inktrace` | `make build` |
| Test | `make test` |
| Format | `make fmt` |
| Lint (gofmt check, go vet) | `make lint` |
| Lint, test and build | `make verify` |

Type checking happens as part of `make build` and `go vet`.

The database is `~/.local/share/inktrace/inktrace.db`; set `INKTRACE_DB` to use
another file, for example when trying out a change.

## Connecting agents

Install the binary with `go install ./cmd/inktrace` (Go's bin folder must be on
`PATH`), then register it once:

| Agent | Command |
| --- | --- |
| Claude Code | `claude mcp add --scope user inktrace -- inktrace mcp` |
| Codex | `codex mcp add inktrace -- inktrace mcp` |

The server works on the project of the folder the agent starts it in. These two
registration commands have not been run here; the tests passed the server to each
agent in per-run settings.

For `codex exec`, the tests also set `default_tools_approval_mode = "approve"`
under `[mcp_servers.inktrace]` in Codex's config; it was not tried without it.
It lets Codex call every tool, `forget` included, without asking.

## Hard rules

- Keep logic in the core package. CLI and MCP code only translate input and output.
- No cgo.
- inktrace never calls an LLM or needs an API key.
- Never overwrite a memory silently: supersede it. `forget` really deletes.
- Never return another project's memories unless explicitly asked. If the project
  is unclear, fail instead of guessing.
- Enforce the token and disk budgets in `docs/decisions/0003-*.md` in the core.
- Tests never touch the user's real database.

## Workflow

- Plan before large changes, and keep diffs small.
- Write tests with new behavior.
- Run `make verify` before declaring work done.
- Don't commit unless asked.
- Update the docs when a change makes them wrong, including "planned" labels.

## More detail

- [Architecture](docs/architecture.md)
- [Conventions](docs/conventions.md)
- [Decisions](docs/decisions/)
