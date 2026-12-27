# inktrace

A local-first memory layer that lets different AI coding agents share what they
learn about a project.

**Status:** early. The CLI and the MCP server (`inktrace mcp`) offer `remember`,
`recall` and `forget` for the current project, with superseding and similar-entry
warnings. A memory can name the files it is about (`--file PATH` in the CLI,
`files` in MCP) and is marked "may be stale" once one of them changes. Recalling
one memory by id also shows the agent, session and commit that saved it, where
known (the CLI records only the commit). A memory saved as global (`--global` in the CLI, `global: true` in MCP)
shows up in every project, and `forget` erases it for all of them.
`inktrace recall --all-projects "words"` searches every project and names each
result's project; it is CLI only and shows no "may be stale" marks.
`inktrace digest` prints the session-start digest for a hook.
The size of each digest and MCP recall is logged, without any text;
`inktrace usage` summarizes the last 90 days across all projects.
Superseded entries are erased 180 days later, on a save; `inktrace prune` erases
all of them at once, in every project (`--dry-run` only counts them).
After moving a repository without a remote, run
`inktrace project link [--merge] OLD_PATH` in its new folder to get its memories
back; `--merge` also keeps any saved there since the move.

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

### Session-start digest

`inktrace digest` prints up to 2,000 characters of the project's and the global
memories, and nothing when there are none. To run it at session start, add this to
`~/.claude/settings.json` (Claude Code) and to `~/.codex/hooks.json` (Codex),
merging it with any hooks already there:

```json
{
  "hooks": {
    "SessionStart": [
      {
        "matcher": "startup|clear|compact",
        "hooks": [
          { "type": "command", "command": "inktrace digest", "timeout": 10 }
        ]
      }
    ]
  }
}
```

Codex skips a new or changed hook until you trust it: run `/hooks` in Codex
after adding it. Until then the digest is missing without an error.

These two files have not been tried as written, nor has `/hooks`: the tests
passed the hook in per-run settings and bypassed Codex's trust check.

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
