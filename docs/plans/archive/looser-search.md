Status: done 2026-12-27
# Looser search
**Goal:** `recall` matches English word forms (test/tests/testing). When no memory has every word, it lists the closest ones, labelled as such, instead of nothing.   **ADR:** `docs/decisions/0003-budgeted-curated-memory.md` (amended in task 6)
## Decisions
- Tokenizer `porter unicode61` on `memories_fts` — built into FTS5; no cgo, no dependency, same external-content table and triggers.
- An old index is rebuilt once, on open, in its own transaction after `migrate` commits — `SQLITE_FULL` ends the whole transaction, so it must not take the other migrations with it.
- The rebuild is skipped while less than a quarter of the page cap is free, and `SQLITE_FULL` is ignored: the old index keeps working — at the cap the rebuild failed after 3.2 s, which every open would repeat.
- The any-word search runs only when the every-word search finds nothing — good matches stay undiluted.
- Closest matches are at most 5 titles under a header line, never full text — a weak match should cost about 150 tokens, not 750; `recall` by id gives the rest.
- New `Store` methods instead of a flag on `Search` — existing callers and tests stay as they are.
- Fallbacks are logged under their own usage path — otherwise "nothing found" would stop showing possible misses. No schema change.
- `Similar` and the similar-entry threshold do not change, though stemming widens `Similar`'s candidates.
## Assumptions
- Stemming is English only; other languages keep roughly today's matching.
- ⚠ Common words ("the", "how") can produce weak matches. Ranking favours rare words, and the header says they are partial; no stop-word list.
- Older binaries can use the new index: the tokenizer is stored in the table definition. Task 2 does not test an actual old binary.
## Touches
- `internal/store/schema.sql`, `internal/store/store.go` (modify)
- `internal/memory/memory.go`, `internal/memory/usage.go` (modify)
- `internal/mcp/mcp.go`, their tests, `README.md`, `docs/architecture.md`, ADR 0003 (modify)
## Measured (throwaway copy, 60-word synthetic memories)
- All existing tests pass with the tokenizer changed. `test timezone` and `failing tests` then find the timezone memory; `timezone bug` needs the fallback.
- Rebuild: 0.26 s for 10,000 memories. Any-word search: 30 ms at 10,000, 344 ms at 114,300 (old index), above the ADR's 50 ms but only after an empty search.
- MCP tool definitions: 1,779 of 2,000 characters.
## Risks
- The quarter-free threshold is a guess; only an empty-enough and a full database were measured.
- A rebuild near the threshold could take seconds, against a 5 s busy timeout for other processes and a 10 s hook timeout.
