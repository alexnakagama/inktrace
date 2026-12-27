# 0004: Export to a JSON file and merge on import

- Status: accepted, implemented (`export` and `import` in the CLI)
- Date: 2026-12-27

## Context

The database exists on one machine only. People need to back it up and to bring
their memories to another machine that may already have its own.

## Decision

`inktrace export FILE` writes the memories of every project and the global ones
to one versioned JSON file, and `inktrace import [--dry-run] FILE` merges such a
file into the database. Copying the SQLite file was rejected: a copy can only
replace a database, not merge into one.

Both are CLI only, cover all projects and do not look for the current one. There
is no MCP tool.

### The file

```json
{
  "format": "inktrace-export",
  "version": 1,
  "global": [],
  "projects": [
    { "aliases": [{ "kind": "path", "value": "/home/me/api" }], "memories": [] }
  ]
}
```

- A memory has `uid`, `kind`, `content` and `created_at`, and where known
  `agent`, `session`, `commit`, `files` (each a `path` and a `hash`),
  `superseded`, `superseded_by` (the replacement's `uid`, absent if it was
  erased) and `superseded_at`. Times are Unix seconds. Local ids are not saved.
- Alias kinds are those of the database: `path`, `git-dir` and `origin`.
- Superseded entries are included, so that a replaced memory does not stay
  current on the other machine.
- The usage log is not included.
- The file is created with mode 0600, never overwrites one, and is not created
  when there is nothing to export. It is not encrypted.

### Compatibility

A binary reads every version from 1 up to its own and rejects a newer one.
Unknown fields are ignored, so a change that an older binary would lose or
misread must raise `version`.

### Validation

The file is untrusted input that ends up in agents' context, so all of it is
checked before the database is opened, and one bad entry rejects the file. The
limits are those of `remember`; file paths must stay inside the project; a
global memory has no files or commit and cannot be superseded by a project one;
a `uid` appears once and has at most 64 characters, as does a `commit`.

This checks the form of the text, not what it says. Only import files you trust.

### Merging

- Import only adds entries and supersedes current ones. A known `uid` keeps its
  local text and project, so importing a file twice adds nothing.
- A current entry of the file with the kind and text of a current local one in
  the same project or scope is not added, and links to it go to the local one.
  Only entries that were there before the import, and that the file does not
  supersede, stand in this way.
- A superseded entry never becomes current again. A link that would cross
  projects (except to a global entry) or form a cycle is not applied, so two
  machines that replaced the same pair in opposite directions do not hide both.
- A replacement that the file does not hold counts as erased.
- Everything happens in one transaction. `--dry-run` rolls it back, so its counts
  are exact.

### Which project

A project of the file is matched by, in order:

1. the local project that holds one of its `uid`s;
2. its `origin`, unless that is an absolute path;
3. only without such an origin, its path or git directory.

No match creates a project, with its portable origin, or else its path and git
directory: those are what `inktrace project link OLD_PATH` needs on a machine
where the folder is elsewhere. A matched project gets no new aliases.

A project is skipped if a step finds two local projects, if step 3 finds one
that has a portable origin, or if the file gives nothing that can be stored. The
rest is imported, each skipped project is named with its number of memories, and
the exit code is 1.

`Recent`, which the digest uses, now sorts by creation time rather than id, so
old imported entries do not push newer local ones out.

## Deviations from the plan

- The plan did not add any entry with the kind and text of a current one. Only
  current entries of the file are matched by text, and only against the entries
  described above. Without those limits an import could form a cycle, or a second
  import could add entries.

## Consequences

- Importing an old backup brings back memories forgotten since: nothing records
  what was forgotten.
- Superseded entries keep their time, so those replaced more than 180 days ago
  are erased on the next save.
- Two machines with different projects at the same path, both without a remote,
  are treated as one project.
- One project cannot be exported alone; sharing with other people is not a goal.
