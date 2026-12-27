Status: done 2026-12-27, released as v0.1.1 (the v0.1.0 workflow failed at `make dist`)
# First release (v0.1.0)
**Goal:** anyone can install inktrace on Linux or macOS from a tagged GitHub release or `go install`, and tell which version they run.
**ADR:** [0003](../../decisions/0003-budgeted-curated-memory.md) (follow-up "Plan the first release"); no new ADR.
## Decisions
- Version comes from `debug.ReadBuildInfo().Main.Version`, not `-ldflags -X` — Go stamps it from the git tag and `go install ...@v0.1.0` sets it too. Checked in a scratch clone: a clean tagged tree gives `v0.1.0`, an untracked file gives `v0.1.0+dirty`.
- `make dist` plus `gh release create`, not GoReleaser — four `go build` calls need no extra tool.
- Archive names carry no version, so `releases/latest/download/<name>` links stay valid.
- Archives bundle the dependencies' license files — their licenses require it for binaries.
- Release is created as a draft — the user publishes it after trying the binaries.
- CI runs `make verify` on Linux and macOS for pushes to `master` and PRs.
## Assumptions
- ⚠ MIT license, copyright "2026 alexnakagama"; the user has not confirmed either.
- ⚠ linux and darwin, amd64 and arm64. Windows compiles but is untested, so it is not shipped.
- Audience is the public: the GitHub repo is already public and has no license.
- No Homebrew, install script, signing or changelog file; GitHub generates the notes.
## Touches
- `internal/version/version.go`, `internal/version/version_test.go` (new)
- `internal/cli/cli.go`, `internal/cli/cli_test.go`, `internal/mcp/mcp.go`, `internal/mcp/mcp_test.go` (modify)
- `LICENSE`, `README.md`, `scripts/dist.sh`, `.github/workflows/ci.yml`, `.github/workflows/release.yml` (new)
- `Makefile`, `.gitignore`, `AGENTS.md`, `docs/architecture.md`, ADR 0003 (modify)
## Risks
- The tests have never run on macOS. Temp folders there sit behind a symlink (`/var` -> `/private/var`), which may break path comparisons in `project`, `memory` or `workspace`. If CI fails, fix that before tagging.
- macOS binaries are unsigned: Gatekeeper may block one downloaded with a browser. The README should lead with `go install`.
- `go install` needs Go 1.27.5 or a toolchain download (`go.mod`).
- A pushed tag is effectively permanent: the Go module proxy caches it. Fix mistakes with v0.1.1, never by moving the tag.
