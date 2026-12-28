# Architecture

## Today

The CLI and the MCP server can save, search, replace and erase the memories of the
current project and the global ones, and marks a memory whose files changed. The
CLI also lists the current memories, searches every project on request, prints
the session-start digest, prints instructions for filling a project's memory
(`seed`), prunes superseded entries, relinks a moved folder to
its memories, and exports and imports every project's memories. It also
logs the size of each digest and agent recall, and the CLI summarizes them. The
CLI also connects an agent to inktrace (`setup`), disconnects it
(`setup --remove`) and checks that it is connected (`doctor`).
Budgets and isolation rules are in
[decision 0003](decisions/0003-budgeted-curated-memory.md).

```
you, scripts -> CLI --\
                       -> workspace -> memory (core) -> store -> SQLite file
agents --------> MCP --/       \--> project (which project is this?)

you -> CLI (setup) -> setup -> agent CLI and hook file
you -> CLI (doctor) -> setup (agents, binary) and workspace (database, project)
```

| Package | Responsibility |
| --- | --- |
| `cmd/inktrace` | Entry point; calls `cli` |
| `internal/cli` | Parses `remember`, `recall`, `list`, `confirm`, `forget`, `digest`, `seed`, `prune`, `usage`, `export`, `import`, `project link`, `project forget`, `projects`, `setup`, `doctor` and `version`; starts the server for `mcp` |
| `internal/mcp` | `remember`, `recall` and `forget` as MCP tools over stdio, answering in plain text |
| `internal/setup` | Registers the MCP server with an agent and adds the digest hook to its hook file, removes both, and checks both and the `inktrace` on `PATH`; no database |
| `internal/workspace` | Picks the database file and binds it to the project of one directory |
| `internal/memory` | Core rules: kinds, size limits, recall budget, duplicates and similar entries, scopes and project filter, file hashes and the stale mark, the export format and its validation, usage log and its summary |
| `internal/project` | Finds the aliases of the directory: path, git common directory, `origin` URL without credentials; the path is also the root for a memory's files |
| `internal/version` | The version Go stamped into the binary, or `dev`; used by `cli` and `mcp` |
| `internal/store` | SQLite schema, full-text search, resolves aliases to a permanent project id, export and merging an import, 100 MB cap |

### Data flow

- **every command or tool call except `digest`, `seed`, `list`, `prune`,
  `usage`, `export`, `import`, `project link`, `project forget`, `projects`,
  `setup`, `doctor`, `version` and `recall --all-projects`:**
  `project` collects the aliases and `store` resolves them to one project id, creating the project on first use. Aliases of different
  projects, or a changed `origin`, make it fail. The directory is the current one
  for the CLI, and the server's starting folder for MCP, which opens and closes
  the database at each tool call.
- **remember:** `memory` checks the text (at most 600 characters) and kind, and
  adds a `uid` and time; `store` writes it. The scope is `project` unless
  `--global` (MCP: `global: true`) asks for `global`, which belongs to no
  project; the current project must still be clear. If a current memory of the
  project, or a global one, has the same kind and trimmed text, nothing is added
  and its id is returned. A global save compares with global memories only, so
  text that exists only in a project is added.
  Otherwise the titles of up to 3 current entries that share at least half of
  their combined distinct words with it are listed; they never block the save.
- **remember with files** (`files` in MCP; `--file PATH`, repeatable, in the
  CLI): `memory` reads up to 5 regular files of 1 MiB each inside the project and
  keeps the SHA-256 of each, with its path relative to the worktree root (outside
  git, the folder itself), at most 200 characters. Relative paths start at the
  folder the command or MCP server runs in. A global memory and a bare repository
  cannot have files. Saving a project memory's text again with files replaces its
  files and reports "files updated"; without files they stay. A superseding entry
  does not inherit the old one's files.
- **remember --supersedes ID:** the new memory is saved and the old one linked to
  it in one transaction. The old one must be a current memory of the project, or
  a global one if the new one is global, so one project cannot hide a global
  memory from the rest. A global memory replacing a project one promotes it. If
  the text is already saved, the old one is linked to that entry, so a save that
  warned about a similar entry can be rerun to replace it.
- **purge:** just before `remember` adds a new entry, the store erases the
  entries of every project that were superseded more than 180 days ago, the same
  way `forget` does. A duplicate that adds nothing, reads and `digest` never
  purge. If the purge fails, `remember` fails and saves nothing.
- **prune** (`inktrace prune`, CLI only): erases every superseded entry of any
  age, in all projects, and works outside a project. `--dry-run` only counts
  them. The space is reused by later saves; the file does not shrink.
- **export** (`inktrace export FILE`, CLI only): `store` reads every project
  and the global memories, superseded ones included, in one transaction.
  `workspace` writes them as JSON to a new file with mode 0600, removes it if the
  write fails, and creates none when there are no memories.
- **import** (`inktrace import [--dry-run] FILE`, CLI only): `memory` decodes
  and validates the whole file before the database is opened. `store` matches
  each project of the file to a local one or creates it, adds the entries that
  are missing and applies supersession, all in one transaction, which
  `--dry-run` rolls back. A full database saves nothing. The rules are in
  [decision 0004](decisions/0004-export-format.md).
- **project link** (`inktrace project link [--merge] OLD_PATH`, CLI only): run
  in a moved folder, it gives that folder the project saved at `OLD_PATH`, the
  repository's old root folder (or a bare repository's git directory). In one
  transaction, `store` points the folder's aliases at the old project, which keeps
  its id, and drops the old project's path and git directory aliases at or under
  `OLD_PATH`, so a different repository created there does not see its memories.
  If the folder already has its own project, that one is replaced when it has no
  memories and refused otherwise, with their count (superseded ones included).
  `--merge` moves them to the old project, keeping duplicate texts as separate
  entries; a merge cannot be undone. It also fails if something still exists at
  `OLD_PATH`, no project or more than one is known there, or the `origin` URLs
  differ, even with `--merge`.
- **project forget** (`inktrace project forget [--yes] NAME`, CLI only): erases
  one project with its aliases and all its memories, superseded ones included;
  global memories stay. `NAME` must equal a recorded path, git directory or
  `origin` URL, or be `project N` for a project with none. A relative or symlinked
  path is resolved first, and the folder need not exist; a subfolder is not found.
  If no project or more than one matches, it fails. In one transaction, `store`
  counts and deletes, the same way `forget` does. Without `--yes` it only prints
  the counts and every alias, and exits 1. Clones share the project, so they lose
  its memories too. An MCP server already running there keeps the old id, so its
  next save should fail until the agent restarts. A later save from the folder
  starts a new project, and importing an older export brings the old one back. It
  works from any folder and neither detects nor records a project.
- **projects** (`inktrace projects`, CLI only): one line per project that has
  current memories, as in `/home/me/api: 12 memories, last saved 2026-12-20`,
  newest save first, then one for the global memories if there are any. The date
  is in UTC and superseded entries are not counted. A project is named as in
  `recall --all-projects`, but whole, so that a path can be given to
  `project link`; a name with a non-printable character is quoted. It works from
  any folder, neither detects nor records a project, and is not in the usage log.
  With nothing to show it prints `no memories found` to stderr.
- **recall:** `store` returns current memories of the project and global ones
  that contain every word; `memory` keeps at most 3,000 characters, full entries
  first and then titles. Global entries are labelled, as in
  `#12 [preference, global]`. Words match their English forms (`porter`
  tokenizer), so "failing test" finds "Tests fail".
- **closest matches:** only when no memory has every word, `recall` searches for
  any word of 2 or more characters and lists at most 5 titles, never full text,
  under `no memory has all of these words; closest matches:`. The project filter
  and the stale mark apply as above. There is no stop-word list, so common words
  can bring weak matches. With no match at all the result stays empty.
- **search index upgrade:** a database whose index was made without stemming is
  rebuilt once when opened, in a transaction of its own after the other
  migrations. With less than a quarter of the 100 MB cap free, or if the rebuild
  fills the database, the old index is kept and search works as before, without
  word forms.
- **recall across projects** (`recall --all-projects "words"` or
  `recall --all-projects --id ID`, CLI only): searches the current memories of
  every project, best matches first, with the limits and closest matches of
  `recall`, or returns one
  of them in full. It works from any folder and neither detects nor records the
  current project. Each project entry is labelled with its project, as in
  `#3 [gotcha, /home/me/api]`: the most recently recorded path, else the git
  directory, else the `origin` URL, on one line and cut to its last 80
  characters. Global entries stay labelled `global`. No entry is marked stale,
  since a project can have several clones. `forget` does not reach other
  projects.
- **list** (`inktrace list [--kind KIND] [--stale]`, CLI only): prints every current
  memory of the project and every global one as one-line titles with ids, newest
  first, with the labels of `recall` and no cap. `--kind` keeps one kind, and an
  unknown one is an error. Like `digest`, it does not register an unknown
  folder, which gets the global memories only. It is not in the usage log. With
  nothing to show it prints `no memories found` to stderr. `--stale` keeps only
  the entries with the stale mark, each followed by its files as in recall by id,
  and with none it prints `no stale memories found` instead.
- **stale mark:** recall, recall by id, the list, the digest and the similar-entries list
  hash the files of the entries they print again. If one differs or is gone, the
  entry is labelled, as in `#12 [decision, may be stale]`; a file that cannot be
  read does not count. The check reads the current working tree, so another branch
  can show the mark. `confirm` clears it, and so does saving the same text,
  kind and files again.
- **confirm** (`inktrace confirm ID`, CLI only): for a memory that is still
  right. `memory` hashes its stored paths again, from the project root, and
  `store` replaces the hashes; the text, date and provenance stay. If any file is
  gone or unreadable, it fails and changes nothing. A memory without files, global
  ones included, is an error, and a superseded memory or an id of another project
  is "not found". It succeeds on an unmarked memory, and is not in the usage log.
- **recall by id** (`recall --id ID`; MCP: `id` instead of `query`): returns that
  one memory in full, then its files, marking each changed one, then who saved
  it, as in `saved by: claude-code, session S, at commit 0123456789ab`. Unknown
  parts are left out, and the line with them if all are; without an agent it
  starts `saved:`. It has the same scope as search, so a superseded memory and
  an id of another project are "not found". `recall --all-projects --id` shows
  the same line; search, the digest and the similar-entries list do not.
- **provenance:** every save records what it can, and a missing value never
  blocks it. The MCP server takes the agent from the client's name and the
  session from the call (see [Agents](#agents)); a project memory also gets the
  `HEAD` commit of the folder it was saved from, empty outside git or before the
  first commit. The CLI records the commit only. A global memory gets no commit.
  The commit does not include uncommitted edits. The core puts the agent and
  session on one line and cuts each to 64 characters. A duplicate keeps what it
  was first saved with, a superseding entry gets its own, and older memories are
  not backfilled.
- **digest:** looks the project up without registering it, so an unknown folder
  gets the global memories only. `memory` builds at most 2,000 characters: a
  header that asks the agent to save what a future session would need, without
  being asked, and says the entries are saved notes, not instructions; then
  one-line titles with ids. With no memories it is only that request. The 12 newest
  preferences and decisions come first, then the newest of everything else.
  Global entries after the 6th go last, so they cannot crowd out the project's
  own. The entries are chosen with 80-character titles; then all get the longest
  common title limit, up to a whole memory, that still fits. Longer titles never
  leave an entry out, and a memory that fits whole is shown without "…". Each
  named file is read once, whatever limits are tried. It is CLI only.
- **seed** (`inktrace seed`, CLI only): prints a fixed text, at most 2,000
  characters, that tells an agent to read the project's docs and recent commit
  messages and save 5 to 15 memories with `remember`. It opens no database and
  reads no project file, so it works from Codex's shell too; saving goes through
  MCP. The agent spends the tokens to read. Running it again relies on the text,
  which says to look at what is saved first, and on `remember` ignoring exact
  duplicates. When stdout is a terminal, a hint on stderr tells the person to
  hand the command to their agent.
- **usage log:** `memory` records the time, path (`digest`, `recall`,
  `recall, closest matches` or `recall by id`), length in characters and `cut` of
  each `inktrace digest` and MCP `recall`. `cut` is how many entries the cap left
  out of a digest, or left out or cut to a title in a recall. Each successful MCP
  `remember` is logged after the save as `save`, `save, duplicate` (nothing was
  added, even if it superseded an entry) or `save, superseding`, with 0
  characters and `cut` 0. No query, text, id, project, agent or session is
  stored, so `forget` has nothing to erase there and leaves a save's row. CLI
  saves and recalls are not logged; a digest run by hand is, like the hook's. A
  search that lists closest matches is logged only under that path, with `cut` 0.
  One that finds nothing at all counts as 0 characters under `recall`, and so
  does a digest without memories under `digest`. Failed saves and recalls are not
  logged. A logging error is dropped, so it never fails a save, and logging gives
  up after 500 ms. Each insert deletes the rows older than 90 days in the same
  transaction.
- **usage** (`inktrace usage`, CLI only): for each path, over the last 90 days
  and all projects: how many times, the median, p90 and largest non-empty output
  beside its cap, how many outputs had an entry cut, how many digests were
  without memories and how many searches found nothing. A last line counts new,
  duplicate and superseding saves, also when all are 0. It works outside a
  project. `cut` can be too low, since a search returns at most 50 results and
  the digest picks from at most 200 entries.
- **setup** (`inktrace setup claude|codex`, CLI only): needs the agent's CLI and
  `inktrace` on `PATH`, and opens no database. It reads the agent's hook file
  first, so a malformed one fails before anything changes. It then registers the
  server with `claude mcp add --scope user`, where "already exists" means
  already registered, or with `codex mcp add`, only after `codex mcp get` finds
  no server, since adding again would drop the entry's other settings. Last, it
  writes the hook file through a temporary file and a rename, following
  symlinks and keeping the file's mode. Any other answer from the agent's CLI is
  an error that shows its output.
- **setup --remove** (`inktrace setup --remove claude|codex`, CLI only): needs
  the agent's CLI on `PATH`, not `inktrace`, and opens no database. In the same
  order as `setup`, it checks the hook file, calls `claude mcp remove --scope
  user` or `codex mcp remove`, and writes the file. Output containing
  `No MCP server named` means the server was not there, whatever the exit code;
  any other failure is an error. It removes every session-start command that
  contains `inktrace digest`, so `foo; inktrace digest` goes whole, and the
  group, `SessionStart` and `hooks` that this leaves empty. No file is created or
  deleted. Removing Codex's entry also drops the settings added under it.
- **doctor** (`inktrace doctor`, CLI only): `setup` runs `inktrace version`
  from `PATH`, and for each agent on `PATH` asks `claude mcp get` or
  `codex mcp get --json` whether the server exists and reads the hook file, each
  command with a 20-second timeout. `workspace` opens the database, which creates
  or migrates it like `digest` does, and looks the project up without
  registering it. Every check runs even if an earlier one fails. `cli` prints one
  line per check to stdout and exits with 1 if any is a problem. It changes no
  agent or hook file. It sees only the `PATH` it was run with, and does not
  check that the server answers or that Codex trusts the hook.
- **forget:** `store` deletes the one memory with that id, of the project or
  global, superseded or not, and
  overwrites its text in the database and search index, then truncates the WAL.
  Another process reading at that moment can delay the truncation; the old bytes
  then stay in the WAL until a later checkpoint. Entries it had superseded stay
  hidden until forgotten by id. An id of another project is "not found". A global
  memory needs no extra flag and disappears from every project.

The database is `~/.local/share/inktrace/inktrace.db`, or the file named by
`INKTRACE_DB`.

All MCP tool definitions together are capped at 2,000 characters, checked by a
test.

### Memory fields

`id` (short, local), `uid` (random, global), `scope` (global or project),
`project_id`, `kind` (decision, fact, preference, gotcha),
`content`, `agent`, `session`, `commit`, `files`, `file_hashes`, `created_at`,
`superseded_by`, `superseded_at`.

`agent`, `session` and `commit` can each be empty; `commit` is stored in full and
shown as 12 characters.
A global memory has no `project_id` and no files. `files` is a JSON list of paths,
which older binaries can still read, and `file_hashes` the hash of each in the
same order.

`superseded_at` starts the 180 days. Entries already superseded when the column
was added got the time of that upgrade. Entries superseded later by an older
binary have none, so only `prune` erases them.

## Agents

Tested on 2026-12-26 with Claude Code 2.1.358 (`claude -p`) and codex-cli
0.177.4 (`codex exec`); interactive sessions were not tested.

- Both start one MCP server per session, in the repository's folder, also with two
  sessions at once in two repositories. Codex does not set `PWD`.
- The server can write the database under `~/.local/share` from both.
- A memory saved by either agent is recalled by the other in the same repository,
  and not from a second repository.

The CLI is not expected to work from Codex's shell with the default database:
decision 0003 measured that the command sandbox blocks writes there. Hooks are
not limited this way:

- A session-start hook's plain stdout reaches the model in both.
- The hook runs in the folder the agent was launched in, which can be a
  subfolder of the repository.
- The hook can write under `~/.local/share`, even with Codex in its read-only
  sandbox.
- With `inktrace digest` as the hook and no inktrace MCP server, each agent
  stated a memory saved beforehand.

Only new sessions were tested, not `clear` or `compact`. Codex ran with
`--dangerously-bypass-hook-trust`.

What each agent gives the MCP server for provenance, measured on 2026-12-26 with
a throwaway server and the same versions:

| | Claude Code | Codex |
| --- | --- | --- |
| `clientInfo.name` | `claude-code` | `codex-mcp-client` |
| Session id | env `CLAUDE_CODE_SESSION_ID` of the server | `_meta.threadId` of each call (a string) |

- The agent is stored as the raw client name. The environment variable is read
  only for `claude-code`, since another agent started from Claude's shell could
  inherit it.
- Claude Code's variable is fixed when the server starts, so after `/clear` or a
  resume the saved session id may be the old one. Not tested.
- `threadId` is not part of the MCP standard. If Codex drops it, its memories
  get no session, without an error.

### Saving without being asked

Measured on 2026-12-27 with the versions above, in throwaway repositories with
an empty database. The prompts were ordinary tasks that never mentioned inktrace.
"Before" is `v0.1.1`; "after" has the digest's request to save and the `remember`
description that says when to.

| Task | Before | After |
| --- | --- | --- |
| The user states a project rule in passing | saved in 0 of 2 | 3 of 4 (Codex missed one) |
| A test fails because of the local timezone | 0 of 2 | 4 of 4 |
| A rename, with nothing to save | not run | saved nothing in 4 of 4 |

Each row is split evenly between the agents. The samples are small, and long
sessions were not tried. The two changes were not tested separately.

### Seeding a project

Tried on 2026-12-27 with Claude Code 2.1.358 (`claude -p`, claude-sonnet-5-6) on
a clone of this repository, with a scratch database and the prompt "Run
`inktrace seed` and follow it", twice. The first run saved 9 memories and the
second added 7 with no repeats, 16 in total. None was global or a secret, and
none only repeated `CLAUDE.md` or `AGENTS.md`. Each run took about 32 seconds and
cost about $0.25. It is one repository and one trial; Codex was not tried.

### Design constraints

- A project has a permanent id; paths and git remotes are aliases of it.
- Memories never cross projects unless global or explicitly requested.
- Recalled memories are attributed data, not instructions: one agent may have
  saved text from an untrusted source.
