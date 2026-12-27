# Tasks: fuller digest titles
Status: not started

- [ ] 1. Lengthen digest titles into the spare budget
  - edit: `internal/memory/memory.go`, `internal/memory/memory_test.go` | read: `internal/memory/memory.go:722-786`, `internal/memory/memory.go:830-836`, `internal/memory/memory_test.go:733-775`
  - contract: `titleEntryMax(m Memory, stale bool, chars int) string` — holds today's `titleEntry` body; `titleEntry(m, stale)` calls it with `titleChars`, so other callers do not change
  - contract: `Digest` keeps its selection loop and `cut`, remembers each shown entry's stale mark, then renders all with the largest limit in `titleChars..MaxContentChars` that keeps the total <= `MaxDigestChars`; update its doc comment
  - cases: one 600-character memory shown whole, no "…"; 12 long ones all shown, equal title lengths, over 80 each, total within 12 characters of the cap; one short and several long, the long ones use its room; 100 long ones, same ids and order as before; multi-byte text; newlines still flattened; stale and global labels counted
  - done: `go test ./internal/memory -run 'TestDigest|TestList|TestUsage'`
- [ ] 2. Check it on real memories (after: 1)
  - contract: use a copy of the database, never the real one; the same ids in the same order as the installed `inktrace digest`, longer titles, at most 2,000 characters
  - done: `d=$(mktemp -d) && sqlite3 -readonly ~/.local/share/inktrace/inktrace.db ".backup $d/i.db" && INKTRACE_DB=$d/i.db go run ./cmd/inktrace digest | tee /dev/stderr | wc -m`

## Fresh session
- [ ] 3. Update the docs from `git diff` + `PLAN.md`
  - edit: `docs/architecture.md` (digest at 161-168), `docs/decisions/0003-budgeted-curated-memory.md` (dated amendment under "Token budget", and "Unverified"); `README.md` and `AGENTS.md` only if a statement is now wrong
  - done: `make verify`
