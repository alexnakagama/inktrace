# Architecture

## Today

The CLI can save and search the memories of the current project. Budgets and
isolation rules are in
[decision 0003](decisions/0003-budgeted-curated-memory.md).

```
you, scripts -> CLI -> memory (core) -> store -> SQLite file
                 \--> project (which project is this?)
```

| Package | Responsibility |
| --- | --- |
| `cmd/inktrace` | Entry point; calls `cli` |
| `internal/cli` | Parses `remember` and `recall`, picks the database file |
| `internal/memory` | Core rules: kinds, size limits, recall budget, project filter |
| `internal/project` | Finds the aliases of the directory: path, git common directory, `origin` URL without credentials |
| `internal/store` | SQLite schema, full-text search, resolves aliases to a permanent project id, 100 MB cap |

### Data flow

- **every command:** `project` collects the aliases and `store` resolves them to
  one project id, creating the project on first use. Aliases of different
  projects, or a changed `origin`, make the command fail.
- **remember:** `memory` checks the text (at most 600 characters) and kind, and
  adds a `uid` and time; `store` writes it.
- **recall:** `store` returns current memories of the project that contain every
  word; `memory` keeps at most 3,000 characters, full entries first and then
  titles.

The database is `~/.local/share/inktrace/inktrace.db`, or the file named by
`INKTRACE_DB`.

### Memory fields

`id` (short, local), `uid` (random, global), `scope` (global or project),
`project_id`, `kind` (decision, fact, preference, gotcha),
`content`, `agent`, `session`, `commit`, `files`, `created_at`, `superseded_by`.

All columns exist. The CLI does not fill `agent`, `session`, `commit` or `files`,
every memory is saved with `project` scope, and nothing sets `superseded_by`.

## Planned

Nothing in this section exists yet.

- `forget`, superseding, duplicate and similar-entry warnings
- `internal/mcp`: MCP tools over stdio, calling `memory` (same release as the CLI)
- session-start digest, run by a hook through the CLI
- global memories, `--all-projects`, `recall` by id, `project link`
- stale marking and purging of superseded entries

## Codex

Untested: inktrace has not been run from Codex. Decision 0003 measured that the
Codex command sandbox blocks writes under `~/.local/share`, so the CLI is not
expected to work there with the default database.

### Design constraints

- A project has a permanent id; paths and git remotes are aliases of it.
- Memories never cross projects unless global or explicitly requested.
- Recalled memories are attributed data, not instructions: one agent may have
  saved text from an untrusted source.

### Open questions

- TODO(verify): Codex runs MCP servers outside its command sandbox.
- TODO(verify): an MCP server can tell which project each session is in.
- TODO(verify): which provenance fields each agent can actually supply.
