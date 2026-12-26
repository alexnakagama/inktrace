# Architecture

## Today

`cmd/inktrace/main.go` is the only code. It prints usage and exits.

## Planned

Nothing in this section exists yet. Budgets and isolation rules are in
[decision 0003](decisions/0003-budgeted-curated-memory.md).

```
you, scripts, hooks -> CLI --\
                              memory (core) -> store -> SQLite file
agents --------------> MCP --/
```

| Package | Responsibility |
| --- | --- |
| `cmd/inktrace` | Entry point; picks the subcommand |
| `internal/memory` | Core logic: remember, recall, forget, supersede, digest, budgets, project filter |
| `internal/project` | Resolves the working directory to a permanent project id |
| `internal/store` | SQLite schema, queries, full-text search |
| `internal/cli` | Terminal commands, calling `memory` |
| `internal/mcp` | MCP tools over stdio, calling `memory` (built after the CLI, same release) |

### Data flow

- **session start:** a hook runs the CLI, which prints a digest of the current
  project plus global memories.
- **remember:** CLI or MCP parses input, `memory` checks limits and duplicates and
  attaches provenance, `store` writes it.
- **recall:** `memory` resolves the project scope, `store` runs a full-text
  search, and `memory` trims the results to the token budget.

### Memory fields

`id` (short, local), `uid` (random, global), `scope` (global or project),
`project_id`, `kind` (decision, fact, preference, gotcha),
`content`, `agent`, `session`, `commit`, `files`, `created_at`, `superseded_by`.

### Design constraints

- A project has a permanent id; paths and git remotes are aliases of it.
- Memories never cross projects unless global or explicitly requested.
- Recalled memories are attributed data, not instructions: one agent may have
  saved text from an untrusted source.

### Open questions

- TODO(verify): database location; `~/.local/share/inktrace/inktrace.db` is proposed.
- TODO(verify): Codex runs MCP servers outside its command sandbox.
- TODO(verify): an MCP server can tell which project each session is in.
- TODO(verify): which provenance fields each agent can actually supply.
