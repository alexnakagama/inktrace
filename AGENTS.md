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
`inktrace list [--kind KIND]` prints every current memory of the project and the
global ones as one-line titles, newest first, with no cap; it is CLI only.
With `--stale` it prints only those marked "may be stale", each with its files.
`inktrace confirm ID` clears that mark on a memory that is still right, by
recording the current content of its files; it is CLI only.
`inktrace digest` prints the session-start digest for a hook.
`inktrace seed` only prints instructions for an agent to fill the project's
memory from its docs and git history; the agent spends the tokens to read them.
It is CLI only and was tried with Claude Code, not with Codex.
`inktrace setup claude|codex` connects an agent: it registers the MCP server and
adds that hook. `inktrace setup --remove claude|codex` undoes both and leaves the
memories.
`inktrace doctor` checks the binary, database, project and each agent's
connection, and says what to do; it is CLI only and repairs nothing.
The size of each digest and MCP recall and the outcome of each MCP save are
logged, without any text; `inktrace usage` summarizes the last 90 days across all
projects.
Superseded entries are erased 180 days later, on a save; `inktrace prune` erases
all of them at once, in every project (`--dry-run` only counts them).
`inktrace export FILE` writes the memories of every project and the global ones
to a new JSON file, and `inktrace import [--dry-run] FILE` merges one into the
database; both are CLI only (see
[decision 0004](docs/decisions/0004-export-format.md)).
After moving a repository without a remote, run
`inktrace project link [--merge] OLD_PATH` in its new folder to get its memories
back; `--merge` also keeps any saved there since the move.
`inktrace projects` lists every project that has memories, with its path, count
and last save, and counts the global ones; it is CLI only.
`inktrace project forget [--yes] NAME` erases a project and all its memories from
any folder, also when its own folder is gone; without `--yes` it only reports
them and exits 1. Clones lose them too, running agents in that project need a
restart, and importing an older export brings it back. It is CLI only.
`inktrace version` (or `--version`) prints the version, which the MCP server also
reports. See the [README](README.md) for installing. The first release is
`v0.1.1`; `v0.1.0` is only a tag, because its release workflow failed.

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
| Build release archives to `dist/` | `make dist` |

Type checking happens as part of `make build` and `go vet`.

The database is `~/.local/share/inktrace/inktrace.db`; set `INKTRACE_DB` to use
another file, for example when trying out a change.

## Connecting agents

Install the binary with `go install ./cmd/inktrace` (Go's bin folder must be on
`PATH`), then run once for each agent:

```sh
inktrace setup claude
inktrace setup codex
```

Each registers the MCP server through the agent's own CLI and adds the
[session-start digest](#session-start-digest) hook to the agent's hook file:
`settings.json` under `CLAUDE_CONFIG_DIR` or `~/.claude`, or `hooks.json` under
`CODEX_HOME` or `~/.codex`. It prints what it added and what was already there,
so it is safe to run again. A server already registered as `inktrace` is left as
it is, and so is a hook file with a session-start command that contains
`inktrace digest`. Adding the hook keeps the rest of the file and the order of
its keys, and indents it with 2 spaces.

Both commands were run twice with the real agent CLIs in throwaway config
folders. No session was started from those folders.

`inktrace setup --remove claude|codex` reverses it: `claude mcp remove --scope
user inktrace` or `codex mcp remove inktrace`, then every session-start command
that contains `inktrace digest` leaves the hook file, along with what that leaves
empty. The file is never deleted. Memories are not touched.

- A compound command such as `foo; inktrace digest` is removed whole, `foo`
  included.
- Removing Codex's entry also drops the settings added under it, such as
  `default_tools_approval_mode`.
- A Claude Code server registered by hand in local or project scope stays.

It was run twice per agent with the real CLIs in throwaway config folders.

`inktrace doctor` reports whether this worked. For each check it prints `ok`,
`note` or `problem`, and it exits with 1 on any problem:

- It runs the `inktrace` found on `PATH`, since agents run that one; another
  version than the one running `doctor` is a note.
- An agent with neither server nor hook, or not on `PATH`, is not connected,
  which is a note. Only one of the two is a problem, and so is having no
  connected agent.
- It asks the agent's CLI only whether a server named `inktrace` exists, not
  what it runs or whether it answers.
- It sees the terminal's `PATH`; an agent started from a desktop launcher may
  have another.
- It does not check whether Codex trusts the hook, so a connected Codex always
  gets a note about `/hooks`.

To register the server by hand instead:

| Agent | Command |
| --- | --- |
| Claude Code | `claude mcp add --scope user inktrace -- inktrace mcp` |
| Codex | `codex mcp add inktrace -- inktrace mcp` |

The server works on the project of the folder the agent starts it in.

For `codex exec`, the tests also set `default_tools_approval_mode = "approve"`
under `[mcp_servers.inktrace]` in Codex's config; it was not tried without it.
It lets Codex call every tool, `forget` included, without asking. `setup` does
not set it.

### Session-start digest

`inktrace digest` prints up to 2,000 characters: a reminder to save what a future
session would need, then the project's and the global memories. With no memories
it prints only the reminder. `setup` makes it run at session start.
To do that by hand, add this to `~/.claude/settings.json` (Claude Code) and to
`~/.codex/hooks.json` (Codex), merging it with any hooks already there:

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
after adding it, also when `setup` added it. Until then the digest is missing
without an error.

Neither hook file has been tried in a session as written, nor has `/hooks`: the
session tests passed the hook in per-run settings and bypassed Codex's trust
check.

## Releasing

The version comes from the git tag, which Go stamps into the binary; there is no
number to edit. A dirty tree adds `+dirty`.

1. Push `master` and wait for CI to pass on Linux and macOS.
2. Tag the commit: `git tag vX.Y.Z`.
3. Push the tag: `git push origin vX.Y.Z`. The release workflow runs
   `make verify` and `make dist`, and creates a draft release.
4. Download an archive from the draft and try it, with `INKTRACE_DB` set to a
   scratch file.
5. Publish the draft.

CI also runs `install.sh`, which installs the latest published release, on Linux
(amd64 and arm64) and macOS. A new release is first covered by the next CI run
after it is published.

Never move a pushed tag: the Go module proxy caches it. Fix a mistake with a new
patch version.

The workflow failed for `v0.1.0` at `make dist` and created no release. It first
completed for `v0.1.1`, published on 2026-12-27. Its checksums and
`go install` were tried, and CI ran every archive except darwin/amd64 (Intel
Macs), which has not been run.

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
