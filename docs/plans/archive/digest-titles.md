Status: done 2026-12-27
# Fuller digest titles
**Goal:** the session-start digest uses its spare characters to show longer titles, within the same 2,000-character cap.   **ADR:** [0003](../../decisions/0003-budgeted-curated-memory.md) (token budget)
## Decisions
- Choose the entries first, exactly as today with 80-character titles, then lengthen — longer titles never push a memory out or change the order.
- One shared title limit for all entries: the largest, from 80 to `MaxContentChars`, at which the whole digest still fits. Short memories leave their room to long ones, and the result is predictable.
- A memory that fits whole is shown whole, still on one line and without "…" — saves a recall by id.
- Digest only: `list`, `recall` titles and similar entries keep 80 characters — `list` is for scanning, and the others share tighter budgets.
- Each entry's files are hashed once, before choosing the limit — trying limits must not repeat disk reads in a hook.
- The header text does not change — its wording was measured to affect whether agents save.
- `cut` in the usage log still counts only entries left out, not shortened titles.
## Assumptions
- ⚠ Digests grow towards 2,000 characters (about 500 tokens) even with few memories. That is the accepted cap, but this project's median is 1,475 today.
- ⚠ The gain shrinks as memories grow: about 80 to 120 characters per title with this project's 12, and almost none once 80-character titles fill the cap.
## Touches
- `internal/memory/memory.go`, `internal/memory/memory_test.go` (modify)
- `README.md`, `AGENTS.md`, `docs/architecture.md`, `docs/decisions/0003-budgeted-curated-memory.md` (modify, only where wrong)
## Risks
- Digest sizes in `inktrace usage` will sit near the cap, so they no longer help judge whether 2,000 is right; `entries cut` still does. The ADR's "Unverified" section must say so.
- Whether longer titles help agents is not measured; fewer recalls by id could mean better titles or less interest.
