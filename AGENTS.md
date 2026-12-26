# inktrace

A local-first memory layer that lets different AI coding agents share what they
learn about a project.

**Status:** early. The CLI has `remember`, `recall` and `forget` for the current
project, with superseding and similar-entry warnings. MCP, the session-start
digest and global memories are planned, not implemented. Use from Codex is
untested.

## Stack

- Go (version in `go.mod`)
- SQLite through `modernc.org/sqlite` (pure Go, no cgo), the only direct
  dependency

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
