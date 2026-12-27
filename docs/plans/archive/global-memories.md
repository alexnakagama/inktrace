Status: done 2026-12-26

# Global memories: `remember --global`

**Goal:** save a memory once, such as "I prefer small diffs", and have it show up in every project's recall and digest.
**ADR:** `docs/decisions/0003-budgeted-curated-memory.md` (settled)

## Decisions
- This feature is the first item under "Planned" in `docs/architecture.md`.
- Saving globally is always explicit: `--global` in the CLI, `global: true` in MCP. The default stays `project`.
- `recall` and the digest include global memories automatically, labelled `#12 [preference, global] …`.
- ⚠ `forget ID` erases a global memory from any project, with no extra flag. Codex set to auto-approve could therefore delete one for all projects. The alternative is to require `forget --global ID`.
- Only a global memory can supersede a global one; otherwise one project could hide it from the rest. A global memory can also supersede one of the current project's, which is how you promote it.
- Saving project text that already exists globally reports "already saved". Saving global text that exists only in a project adds it.
- In the digest, global entries after the 6th go last, so they can't crowd out the project's own. The 2,000-character cap stays.
- A folder inktrace doesn't know yet now gets the global entries in its digest, and is still not recorded.

## Assumptions
- No migration: `schema.sql` already has `scope` and a nullable `project_id`.
- `remember --global` still fails when the current project is unclear, like every other command.
- MCP definitions measure 1,132 of 2,000 characters today, so one more field fits.
- Out of scope: `--all-projects`, `recall` by id, `project link`, stale marking, purging.

## Risks
- The project filter is loosened in both the store and the core. Tasks 1 and 2 each test that another project's memories still never appear.
- A wrong global memory reaches every project, so the MCP field description must say to use it only for notes true everywhere.

## Touches
- Modify: `internal/store/store.go`, `internal/memory/memory.go`, `internal/workspace/workspace.go`, `internal/cli/cli.go`, `internal/mcp/mcp.go`, their tests
- Docs: `AGENTS.md`, `docs/architecture.md`, `docs/decisions/0003-budgeted-curated-memory.md`
