# 0001: Local-first storage in SQLite

- Status: accepted, not implemented
- Date: 2026-12-26

## Context

inktrace serves one user on one machine. Several agents may use it at once.

## Decision

Store everything in one SQLite file in WAL mode with a busy timeout, using the
pure-Go driver `modernc.org/sqlite`. Search with FTS5. Run no daemon: each
process opens the file itself.

## Consequences

- Nothing to host, and cross-compilation needs no C toolchain.
- SQLite allows one writer at a time, so writes must stay short.
- Full-text search misses synonyms. Add embeddings only if real misses show up.
- Multi-machine or team sync would need a new decision.
