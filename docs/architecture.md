# Architecture

## Today

The CLI can save, search, replace and erase the memories of the current project.
Budgets and isolation rules are in
[decision 0003](decisions/0003-budgeted-curated-memory.md).

```
you, scripts -> CLI -> memory (core) -> store -> SQLite file
                 \--> project (which project is this?)
```

| Package | Responsibility |
| --- | --- |
| `cmd/inktrace` | Entry point; calls `cli` |
| `internal/cli` | Parses `remember`, `recall` and `forget`, picks the database file |
| `internal/memory` | Core rules: kinds, size limits, recall budget, duplicates and similar entries, project filter |
| `internal/project` | Finds the aliases of the directory: path, git common directory, `origin` URL without credentials |
| `internal/store` | SQLite schema, full-text search, resolves aliases to a permanent project id, 100 MB cap |

### Data flow

- **every command:** `project` collects the aliases and `store` resolves them to
  one project id, creating the project on first use. Aliases of different
  projects, or a changed `origin`, make the command fail.
- **remember:** `memory` checks the text (at most 600 characters) and kind, and
  adds a `uid` and time; `store` writes it. If a current memory of the project
  has the same kind and trimmed text, nothing is added and its id is returned.
  Otherwise the titles of up to 3 current entries that share at least half of
  their combined distinct words with it are listed; they never block the save.
- **remember --supersedes ID:** the new memory is saved and the old one linked to
  it in one transaction. The old one must be a current memory of the project. If
  the text is already saved, the old one is linked to that entry, so a save that
  warned about a similar entry can be rerun to replace it.
- **recall:** `store` returns current memories of the project that contain every
  word; `memory` keeps at most 3,000 characters, full entries first and then
  titles.
- **forget:** `store` deletes the one memory with that id, superseded or not, and
  overwrites its text in the database and search index, then truncates the WAL.
  Another process reading at that moment can delay the truncation; the old bytes
  then stay in the WAL until a later checkpoint. Entries it had superseded stay
  hidden until forgotten by id. An id of another project is "not found".

The database is `~/.local/share/inktrace/inktrace.db`, or the file named by
`INKTRACE_DB`.

### Memory fields

`id` (short, local), `uid` (random, global), `scope` (global or project),
`project_id`, `kind` (decision, fact, preference, gotcha),
`content`, `agent`, `session`, `commit`, `files`, `created_at`, `superseded_by`.

All columns exist. The CLI does not fill `agent`, `session`, `commit` or `files`,
and every memory is saved with `project` scope.

## Planned

Nothing in this section exists yet.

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
