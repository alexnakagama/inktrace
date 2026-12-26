# Conventions

These are starting conventions, chosen before there was code to derive them from.

## Code

- `gofmt` formatting; `go vet` must pass.
- Short, lowercase package names. No `util` or `common` packages.
- Pass `context.Context` first to functions that do I/O.
- Prefer the standard library; justify each new dependency.

## Errors

- Wrap with context: `fmt.Errorf("open store: %w", err)`.
- Return errors; only `main` exits the process.
- Results go to stdout, errors and diagnostics to stderr. The MCP server will
  use stdout for its protocol, so stray prints would break it.

## Tests

- Standard `testing` package, table-driven where there are several cases.
- Each database test uses its own file under `t.TempDir()`.
- Test behavior through the core package; keep CLI and MCP tests thin.
