<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/inktrace-ring-logo-dark.svg">
    <img src="assets/inktrace-ring-logo.svg" alt="inktrace" width="360">
  </picture>
</p>

inktrace is a local-first memory layer that lets different AI coding agents share
what they learn about a project. Claude Code and Codex save and search short
memories through MCP, and you can do the same from the command line. Everything
stays in one SQLite database on your machine. inktrace never calls an LLM and
needs no API key.

It is early software.

## How it works

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/inktrace-architecture-dark.svg">
    <img src="assets/inktrace-architecture.svg" alt="Coding agents reach inktrace through its MCP server and you through its CLI. A session-start hook runs inktrace digest. Both go through the workspace to the memory core and project detection, then the store and one SQLite file. The CLI also connects agents through agent setup, which does not use the workspace." width="720">
  </picture>
</p>

- Agents call `remember`, `recall` and `forget` through the MCP server. You and
  your scripts use the CLI, which also prints the digest that each new session
  starts with.
- Both are thin layers over the same code, so the rules on size, superseding and
  project separation apply to both.
- `inktrace setup` connects an agent by registering the MCP server and the
  session-start hook. It does not open the database.
- A memory belongs to the project of the folder it was saved from, unless it is
  global.

[docs/architecture.md](docs/architecture.md) describes each package and data
flow.

## Install

On Linux or macOS (amd64 or arm64), without Go:

```sh
curl -fsSL https://raw.githubusercontent.com/alexnakagama/inktrace/master/install.sh | sh
```

[install.sh](install.sh) downloads the latest release, checks its checksum and
puts the binary in `~/.local/bin`. It does not use `sudo` or edit your shell's
files; if that folder is not on your `PATH`, it prints the line to add. Run it
again to update. To choose the folder or the release:

```sh
curl -fsSL https://raw.githubusercontent.com/alexnakagama/inktrace/master/install.sh |
  INKTRACE_INSTALL_DIR="$HOME/bin" INKTRACE_VERSION=v0.2.5 sh
```

`inktrace version` prints the version you are running.

### With Go

With Go 1.27.5, or an older Go that can download that toolchain:

```sh
go install github.com/alexnakagama/inktrace/cmd/inktrace@latest
```

The binary goes to `$(go env GOPATH)/bin`, or `GOBIN` if set. That folder must be
on your `PATH`.

### From a release archive, by hand

There are archives for Linux and macOS, on amd64 and arm64. Pick yours, then
download it with the checksums and check it before unpacking:

```sh
archive=inktrace_linux_amd64.tar.gz   # or linux_arm64, darwin_amd64, darwin_arm64
base=https://github.com/alexnakagama/inktrace/releases/latest/download
curl -fLO "$base/$archive"
curl -fLO "$base/checksums.txt"
sha256sum -c --ignore-missing checksums.txt   # macOS: shasum -a 256 -c --ignore-missing checksums.txt
```

The check must print your archive's name followed by `OK`. Then unpack it and
move the binary to a folder on your `PATH`, for example:

```sh
mkdir inktrace-release
tar -xzf "$archive" -C inktrace-release
mkdir -p ~/.local/bin
mv inktrace-release/inktrace ~/.local/bin/
```

The macOS binaries are not signed, so Gatekeeper may block one downloaded with a
browser. The install script and `go install` normally avoid this.

## Connect your agents

Run once for each agent you use:

```sh
inktrace setup claude
inktrace setup codex
```

This registers the MCP server (`inktrace mcp`) through the agent's own CLI, and
adds a session-start hook that runs `inktrace digest`, so each session starts
with a short list of what is already known. It prints what it added and is safe
to run again.

**Codex:** it skips a new or changed hook until you trust it. Run `/hooks` in
Codex after `setup`. Until then the digest is missing, without an error.

To do it by hand instead, see [AGENTS.md](AGENTS.md#connecting-agents).

### Disconnect an agent

```sh
inktrace setup --remove claude
inktrace setup --remove codex
```

This unregisters the MCP server through the agent's own CLI and takes the digest
hook out of its hook file. Your memories stay. The flag goes before the agent's
name, and it is safe to run again.

- Every session-start command that contains `inktrace digest` is removed whole.
  If you joined another command to it, such as `foo; inktrace digest`, `foo`
  goes too.
- For Codex, settings you added under the server's entry, such as
  `default_tools_approval_mode`, are removed with it.

### Check the connection

From a project folder:

```sh
inktrace doctor
```

It checks the `inktrace` that agents run, the database, the project of the folder
and each agent's MCP server and hook, and says what to do about what is wrong. It
repairs nothing, and exits with 1 if it finds a problem.

- It looks for `inktrace` and the agents on your terminal's `PATH`. An agent
  started another way, such as from a desktop launcher, may have a different one.
- It checks that the server and hook are set up, not that they work in a session.
- It cannot tell whether Codex trusts the hook; run `/hooks` in Codex to see.

## Start with what a project already has

A project's memory starts empty. To fill it from the project's docs and git
history, ask your agent, in that project's folder:

> Run `inktrace seed` and follow it.

`seed` only prints instructions. It reads no files, opens no database and saves
nothing itself. The agent does the work: it reads the docs and recent commit
messages, which spends its tokens, saves what it finds with `remember`, and lists
what it saved so you can have any of it forgotten.

It was tried with Claude Code, not with Codex.

## Usage

Agents use the `remember`, `recall` and `forget` tools. From a project folder,
you can use the same memory yourself:

```sh
inktrace remember --kind gotcha "Tests need INKTRACE_DB set to a scratch file"
inktrace remember --file Makefile "make verify runs lint, test and build"
inktrace recall "tests"
inktrace recall --id ID  # the full text of one memory
inktrace list
inktrace list --kind gotcha
inktrace list --stale   # only memories whose files changed
inktrace confirm ID     # still right after its files changed
inktrace forget ID
```

- Kinds are `decision`, `fact` (the default), `preference` and `gotcha`.
- Flags go before the quoted text.
- `--supersedes ID` replaces a memory that is no longer true.
- `--file PATH` names a file the memory is about. The memory is marked "may be
  stale" once that file changes.
- `--global` makes a memory show up in every project.
- `inktrace recall --all-projects "words"` searches every project.

`inktrace help` lists every command.

`inktrace list --stale` shows each marked memory with its files and which of them
changed; `inktrace recall --id ID` prints its full text. Then:

- If it is wrong, replace it with `inktrace remember --supersedes ID`.
- If it is useless, remove it with `inktrace forget ID`.
- If it is still right, run `inktrace confirm ID`. This clears the mark and keeps
  everything else. It fails if one of the files is gone; then save the same text
  again with the same `--kind` and the files that remain.

A memory belongs to the project of the current folder. Clones and worktrees of a
repository share one project. If you move a repository that has no remote, run
this in its new folder:

```sh
inktrace project link OLD_PATH
```

`inktrace projects` lists every project that has memories, with its path and how
many it has, so you can look up `OLD_PATH` there. It works from any folder.

If you already saved memories there since the move, add `--merge` to keep them
too.

## Forget a project

```sh
inktrace project forget NAME         # only report what would be erased
inktrace project forget --yes NAME   # erase it for good
```

`NAME` is what `inktrace projects` prints, or any other path recorded for the
project. It works from any folder, also after the project's folder is deleted.
Give a name that `projects` shows quoted without the quotes.

- It erases all the project's memories, superseded ones included. Global memories
  stay.
- Clones and worktrees share one project, so all of them lose its memories. The
  report lists every path and URL the project is known by.
- Restart any agent running in that project; its next save should fail until you
  do.
- A later save from that folder starts a new, empty project.
- Importing an older export brings the project back.

## Back up or move your memories

```sh
inktrace export memories.json
inktrace import --dry-run memories.json   # count what would change
inktrace import memories.json
```

`export` writes the memories of all projects and the global ones to a new file;
it never overwrites one. `import` merges such a file into the database, on this
machine or another: it adds what is missing, supersedes what the file replaced,
and can be run twice. A project it cannot identify is skipped and named, the
rest is imported, and the exit code is 1.

- The file is plain text, readable by you only. Keep it as safe as the database.
- **Only import files you trust.** Their text reaches your agents.
- Importing an old backup brings back memories you have forgotten since.
- A repository with a remote is recognized wherever you clone it. For a project
  without one that is in another folder now, run
  `inktrace project link OLD_PATH` in the new folder after importing.

The format and the merge rules are in
[decision 0004](docs/decisions/0004-export-format.md).

## Where your data lives

The database is `~/.local/share/inktrace/inktrace.db`. Set `INKTRACE_DB` to use
another file.

Memories are stored as plain text, without encryption, so do not save secrets in
them. What an agent recalls, and the session-start digest, become part of that
agent's conversation and go wherever the agent sends it.

`forget` really deletes, and forgetting a global memory removes it from every
project. Superseded entries are erased 180 days later, on a save;
`inktrace prune` erases all of them at once, in every project (`--dry-run` only
counts them).

The database also logs the size of each digest and MCP recall and the outcome of
each MCP save, without any text. `inktrace usage` summarizes the last 90 days
across all projects.

## Limits

Size limits:

| What | Cap |
| --- | --- |
| One memory | 600 characters |
| Session-start digest | 2,000 characters |
| One `recall` | 3,000 characters |
| Database | 100 MB |
| Files named by one memory | 5, each inside the project and at most 1 MiB |

`inktrace list` has no cap.

What to expect:

- It only knows what you or an agent chose to save.
- Search matches keywords, and English word forms such as "test" and "testing".
  When no memory has every word, `recall` lists up to 5 titles of the closest
  ones and says so; these can be weak matches. It can still miss a memory worded
  differently.
- "May be stale" means the file changed in any way, in the current working tree.
- Both agents have delivered the digest and written through MCP in session tests,
  but the hook files that `setup` writes, and Codex's `/hooks` step, have not been
  tried in a real session. See [AGENTS.md](AGENTS.md#connecting-agents).
- Windows is not supported.

## License

[MIT](LICENSE). Release archives include the licenses of the dependencies under
`third_party/`.
