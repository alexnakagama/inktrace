# ADR 0003: Curated memories with fixed token and disk budgets

Status: Accepted, partly implemented (see [architecture](../architecture.md))
Date: 2026-12-26

## Context

We must decide what inktrace keeps and how it reaches agents, because that sets
its token cost and disk use. Storage (0001) is already decided.

Constraints, most important first:

1. Low token use, including in sessions that never need a memory.
2. Useful without the user or agent having to remember to ask.
3. Bounded disk use.
4. Works from Claude Code and Codex, several sessions at once.
5. Room to grow in memories, projects and, later, machines.

Assumptions: one user, one machine, explicit saves, well under 100,000 memories.

### Measured on this machine

Synthetic data, about 60 words per memory; throwaway code, not in this repo.

| Check | Result |
| --- | --- |
| Disk per memory, with full-text index | about 1.2 KB |
| 10,000 / 100,000 memories | 11.8 MB / 114.8 MB |
| Median search at 10,000 / 100,000 | 0.5 ms / 4 ms (slowest 30 ms) |
| `modernc.org/sqlite` v1.64.0 | FTS5 works; test binary 11 MB |
| 8 processes, 200 writes each | no lock errors; slowest write 129 ms |
| `codex sandbox` writing under `~/.local/share` | **blocked**, read-only file system |

Sizes and search times used Python's SQLite; the last three rows did not.

## Options considered

### A. Shared Markdown files
Each project has an index file and topic files that agents read and edit.
- Pros: almost nothing to build; easy to read and edit by hand.
- Cons: the index costs more tokens as it grows; concurrent edits can clobber
  each other; provenance and limits rely on agents following instructions.

### B. Curated store with budgets
Agents save short memories to SQLite. A small digest is pushed at session start;
everything else is fetched by search. inktrace enforces every limit.
- Pros: token cost stays flat as the store grows; disk has a hard cap.
- Cons: only knows what agents choose to save; keyword search misses synonyms.

### C. Capture everything, then summarize and embed
Hooks record transcripts; a model condenses them; vector search retrieves them.
- Pros: nothing depends on agents choosing to save; finds paraphrases.
- Cons: spends tokens on summaries, needs a model, stores far more, keeps secrets
  and noise, and needs a transcript parser per agent.

## Comparison

Constraints 1 to 3 dominate.

| | A. Files | B. Budgeted store | C. Capture all |
| --- | --- | --- | --- |
| Tokens per session | grows with index | fixed cap | cap possible, plus summary cost |
| Recall quality | depends on index | good for keywords | best for paraphrases |
| Disk | small, no cap | small, hard cap | largest |
| Concurrent sessions | weak | tested | same as B |
| Build effort | lowest | moderate | highest |
| Reversible | easy | easy, export to files | hard, data is messy |

## Decision

Option B.

```
session start -> hook -> digest (max 2,000 chars) --> agent
agent -> MCP: recall / remember / forget --\
you, scripts, hooks -> CLI -----------------> core -> SQLite (max 100 MB)
```

### Token budget

Estimates assume about 4 characters per token.

| Path | Cap | Approx. tokens |
| --- | --- | --- |
| Digest, once per session | 2,000 chars | 500 |
| `recall`, per call | 3,000 chars | 750 |
| One memory | 600 chars | 150 |
| MCP tool definitions, all together | 2,000 chars | 500 |

- The digest lists preferences and decisions first, then recent items, as one-line
  titles with ids. With no memories, it prints nothing.
  **Amended 2026-12-27:** it starts by asking the agent to save what a future
  session would need, without being asked, and prints that also with no memories.
  The `remember` description says when to save. Before, agents saved nothing
  unless told to; see [architecture](../architecture.md#saving-without-being-asked).
  **Amended 2026-12-27:** titles use the room left under the cap. The entries are
  chosen with 80-character titles, as before, and then share the longest title
  limit that fits, up to a whole memory, so the same entries appear in the same
  order. `list`, `recall` titles and similar entries keep 80 characters. A digest
  with few memories can now come close to the cap, about 500 tokens. The gain
  shrinks as memories are added.
- `recall` returns the best matches in full until the budget is used, then titles
  only. One call is usually enough; `recall` with an id fetches a full entry.
- Output is plain text with short ids. Session, commit and file details appear
  only on request.
- Three tools only. Superseding is an option on `remember`.

**Amended 2026-12-27:** search is looser, within the same caps.

- The full-text index stems English words (`porter unicode61`, built into FTS5),
  so "failing test" finds "Tests fail". Other languages match about as before.
  The similar-entry threshold did not change, though stemming widens which
  entries are compared.
- When no memory has every word, `recall` also searches for any word of 2 or more
  characters, and lists at most 5 titles under a header that says they are
  partial matches. A weak match then costs about 150 tokens, not 750.
- These are logged as `recall, closest matches`. A `recall` that found nothing
  now means not even one word matched, so count both as possible misses.
- An existing index is rebuilt once, on open. The rebuild is skipped while less
  than a quarter of the page cap is free, or if it fills the database; the old
  index keeps working. At the cap, a rebuild failed after 3.2 s, which every open
  would have repeated.

Measured with synthetic 60-word memories on a throwaway copy:

| Check | Result |
| --- | --- |
| Rebuild at 10,000 memories | 0.26 s |
| Any-word search at 10,000 | 30 ms |
| Any-word search at 114,300, old index | 344 ms |

The last is above the 50 ms that would make us revisit this decision, at more
memories than assumed, and only runs after a search that found nothing. The
quarter-free threshold is a guess: only an empty enough and a full database were
measured. A rebuild near it could take seconds, against a 5 s busy timeout for
other processes and a 10 s hook timeout. An older binary should be able to use
the new index, but that was not tried.

**Amended 2026-12-27:** `inktrace list` prints every current memory of the
project and the global ones as one-line titles, with no cap, so a person can
review them. It is CLI only, so MCP keeps three tools and neither the digest nor
the tools point agents to it. An agent with shell access can still run it and
get uncapped output.

### Keeping memories useful

- `remember` rejects long entries, ignores exact duplicates, and returns similar
  entries so the agent can supersede one.
- Superseded entries leave the digest and search at once.
- Entries whose files changed since they were saved are marked "may be stale".
  The agent names the files; nothing is guessed from the text.

**Amended 2026-12-26:** the check compares a SHA-256 of each file, taken at save,
not the commit. A commit check marks files that had uncommitted edits at save as
stale from the start (tested), and needs git. Limits of the hash:

- Any edit marks the entry, even an unrelated one.
- It reads the current working tree, so another branch can show the mark.
- At most 5 files per memory, regular files inside the project of at most 1 MiB,
  and paths of at most 200 characters. Global memories have none, since a path
  means nothing in another project.

**Amended 2026-12-27:** `inktrace list --stale` prints only the marked entries,
each with its files, so a person can find and fix outdated ones. It only
reports: nothing is superseded or erased on its own.

**Amended 2026-12-27:** `inktrace confirm ID` clears the mark of a memory that is
still right: it hashes the stored files again and changes nothing else. It is CLI
only, so MCP keeps three tools, and an agent clears the mark by saving again. It
fails if a file is gone, since the memory then likely needs other files. Nothing
records when or by whom a memory was confirmed.

### Disk budget

- Default cap 100 MB, enforced with SQLite's `max_page_count`. That is roughly
  80,000 memories at the measured size.
- The write-ahead log sits outside that cap, so limit it with
  `journal_size_limit` and regular checkpoints.
- Superseded entries are purged 180 days after they are superseded, on the next
  save of a new entry. Active entries are never deleted automatically: at the
  cap, `remember` fails and suggests `inktrace prune`, which erases all
  superseded entries of every project, whatever their age.
- Never store transcripts, file contents or diffs.

### Project isolation

All projects share one database file, but each memory has exactly one scope:

- **Project** (default): visible only in that project.
- **Global**: visible everywhere; must be requested explicitly when saving.

Rules:

- inktrace resolves the project from the working directory. Agents never name it.
- The digest and `recall` return the current project plus global memories,
  labelled as global. Other projects need an explicit `--all-projects`, with each
  result labelled.
  **Amended 2026-12-26:** `--all-projects` exists in the CLI only, so the MCP
  tools cannot reach other projects. Its results carry no "may be stale" mark: a
  project can have several clones, so which files to compare is unclear.
- Only a global memory can supersede a global one. A global memory can also
  supersede one of the current project's.
- `forget` erases a global memory from any project, for all of them, with no
  extra flag. An agent allowed to call `forget` without asking can therefore do
  that.
- In the digest, global entries after the 6th go last. Its cap does not change.
- Each project has a permanent id. Paths, git common directories and `origin`
  URLs are aliases of it, so adding a remote later does not orphan memories.
- Clones and worktrees share a project. Forks with a different `origin` do not.
- A moved repo without a remote is reattached with `inktrace project link`, run
  in its new folder with the old path.
- If aliases point to different projects, or none can be resolved, project saves
  and recalls fail with an explanation. inktrace never guesses or merges. The one
  exception is explicit: `project link --merge` moves the memories of the new
  folder's project into the old one, never across different `origin` URLs.
- The filter lives in one place in the core, with tests that try to leak memories
  between projects.

One file per project would isolate more strongly, but complicates global memories
and the total disk cap.

### Reaching both agents

Codex runs shell commands in a sandbox that blocked writes to the database's
folder. MCP is therefore the main path for agents, and the CLI serves people,
scripts and hooks. **This amends 0002:** the CLI is still built first, but MCP
belongs in the first usable release, not later.

### Room to grow

- Give each memory a random global id beside its short local one. This is cheap
  now, hard to add later, and needed for any sync.
- Keep search behind an interface so embeddings can be added.

## Consequences

- Gains: token cost per session does not grow with the store, disk use is capped,
  and there are no services or API keys.
- Accepted: agents may forget to save; keyword search misses some matches; caps
  are first guesses.
- Revisit if: more than 1 in 5 recalls misses a memory that exists (consider
  embeddings), agents rarely save unprompted (consider narrow capture), search
  exceeds 50 ms, or a second machine is needed.

**Amended 2026-12-27:** to judge "rarely save unprompted", the usage log also
records each agent save as new, duplicate or superseding, and each digest without
memories, so that agents saving nothing does not look like inktrace never running.
`inktrace usage` shows saves next to digests. It is a hint, not a save rate:

- Saves the user asked for, such as those after `inktrace seed`, count too.
- All projects are counted together, including ones with nothing worth saving.
- A digest is not a session: the hook also runs on `clear` and `compact`, and
  people can run it by hand.
- Digests without memories were not logged before, so they are undercounted for
  up to 90 days after upgrading.

## Unverified

- Whether a 2,000-character digest is the right size. Digest and recall sizes are
  logged since 2026-12-27 (see [architecture](../architecture.md#data-flow)):
  run `inktrace usage` after two weeks of real use and compare with the caps.
  Since titles fill the spare room, digest sizes no longer help judge this; how
  many digests had entries cut still does.
- Whether longer digest titles help agents. It is not measured, and fewer recalls
  by id could mean better titles or less interest.

Verified since (2026-12-26, `claude -p` and `codex exec`; see
[architecture](../architecture.md#agents)): an MCP server started by Codex can
write to the database folder, and each session gets its own server in its
project's folder. Both agents' session-start hooks also deliver the digest of a
new session.

## Follow-ups

- ~~Decide how much provenance each agent can supply.~~ Done (2026-12-26): agent,
  session and commit, shown only by recall by id (see
  [architecture](../architecture.md#agents)).
- ~~Plan the first release with `plan-feature`.~~ Done (2026-12-27).
