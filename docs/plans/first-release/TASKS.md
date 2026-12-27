# Tasks: first release
Status: tasks 1-8 done; next is task 9 (release), in a fresh session

- [x] 1. Add the version package
  - edit: `internal/version/version.go` (new), `internal/version/version_test.go` (new)
  - contract: `String() string` — build info's main version; `dev` if missing, empty or `(devel)`
  - contract: `String` wraps an unexported pure function of `(*debug.BuildInfo, bool)`; table-test that
  - done: `go test ./internal/version`
- [x] 2. Show the version in the CLI and MCP server
  - edit: `internal/cli/cli.go`, `internal/cli/cli_test.go` | read: `internal/cli/cli.go:19-110`, `internal/cli/cli_test.go:12-32,387-456`
  - edit: `internal/mcp/mcp.go`, `internal/mcp/mcp_test.go` | read: `internal/mcp/mcp.go:32-34`, `internal/mcp/mcp_test.go:31-53`
  - contract: `inktrace version` and `--version` print `inktrace <version>` to stdout, exit 0, open no database
  - contract: `inktrace version extra` is a usage error; `version` is listed in `usage`
  - contract: `sdk.Implementation.Version` is `version.String()`; assert through the client's `InitializeResult`
  - done: `go test ./internal/cli ./internal/mcp`

--- session cut: Go code -> packaging ---

- [x] 3. Add the license
  - edit: `LICENSE` (new)
  - contract: standard MIT text; confirm license and copyright name with the user first
  - done: `head -3 LICENSE`
- [x] 4. Build release archives (after: 1, 3)
  - edit: `scripts/dist.sh` (new), `Makefile`, `.gitignore` | read: `Makefile:1-21`
  - contract: `make dist` writes `dist/inktrace_{linux,darwin}_{amd64,arm64}.tar.gz` and `dist/checksums.txt`
  - contract: each archive holds `inktrace`, `LICENSE`, `README.md` if present, and `third_party/<module path>/` with that module's `LICENSE*`, `COPYING*` and `NOTICE*` files
  - contract: modules come from `go list -deps ./cmd/inktrace` run per target; a module with no license file fails the build
  - contract: `CGO_ENABLED=0 go build -trimpath -ldflags='-s -w'`; the targets build in parallel, and any failure fails the script
  - contract: ignore `/dist/` in git, or the version gets `+dirty`; checksums use `sha256sum`, or `shasum -a 256` without it
  - done: `make dist && (cd dist && sha256sum -c checksums.txt) && tar -xzOf dist/inktrace_linux_amd64.tar.gz inktrace > bin/inktrace-dist && chmod +x bin/inktrace-dist && bin/inktrace-dist version`
- [x] 5. Add CI
  - edit: `.github/workflows/ci.yml` (new)
  - contract: push to `master` and PRs; matrix `ubuntu-latest`, `macos-latest`; `make verify`; `permissions: contents: read`
  - contract: `actions/checkout@v7`, `actions/setup-go@v7` with `go-version-file: go.mod`
  - done: `python3 -c 'import yaml; yaml.safe_load(open(".github/workflows/ci.yml"))'`; the real check is task 9
- [x] 6. Add the release workflow (after: 4)
  - edit: `.github/workflows/release.yml` (new) | read: `.github/workflows/ci.yml`
  - contract: on tags `v*`; `permissions: contents: write`; checkout with `fetch-depth: 0` so Go sees the tag
  - contract: `make verify`, `make dist`, fail unless the linux/amd64 binary prints `inktrace $GITHUB_REF_NAME`
  - contract: then `gh release create "$GITHUB_REF_NAME" dist/* --draft --verify-tag --generate-notes`, with `GH_TOKEN`
  - done: `python3 -c 'import yaml; yaml.safe_load(open(".github/workflows/release.yml"))'`

--- session cut: packaging -> docs ---

- [x] 7. Write the README (after: 2, 4)
  - edit: `README.md` (new) | read: `AGENTS.md:1-115`, `internal/cli/cli.go:19-45`
  - contract: logo (`assets/inktrace-logo.svg`, dark variant via `<picture>`), what it is, install, `setup`, short usage, where data lives, limits, license
  - contract: install by `go install github.com/alexnakagama/inktrace/cmd/inktrace@latest` first, then archives with a checksum check
  - contract: say Codex needs `/hooks` trust; do not claim more testing than `AGENTS.md` does
  - done: `for f in $(grep -oE 'assets/[a-z.-]+' README.md); do ls "$f" || exit 1; done`

## Fresh session
- [x] 8. Update the docs from `git diff` + `PLAN.md`
  - edit: `AGENTS.md` (status, commands table), `docs/architecture.md:22-31` (package table, `version`), `docs/decisions/0003-budgeted-curated-memory.md:206-211` (strike the follow-up)
  - contract: add a short "Releasing" section to `AGENTS.md`: green CI, tag, push tag, try the draft, publish
  - done: `make verify`
- [ ] 9. Release, asking the user before each push, tag and publish (after: all)
  - contract: commit and push `master`; CI green on both systems; then tag `v0.1.0` and push the tag
  - contract: try the draft's linux/amd64 archive with `INKTRACE_DB` set to a scratch file, then publish
  - done: `gh release view v0.1.0` shows 5 assets, and `GOBIN=$(mktemp -d) go install github.com/alexnakagama/inktrace/cmd/inktrace@v0.1.0` succeeds
