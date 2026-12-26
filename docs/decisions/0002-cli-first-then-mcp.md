# 0002: CLI first, then MCP

- Status: accepted, amended by [0003](0003-budgeted-curated-memory.md), implemented (`remember`, `recall` and `forget` in the CLI and over MCP)
- Amendment: MCP is part of the first usable release, because Codex's sandbox
  blocks the CLI from writing to the database folder
- Date: 2026-12-26

## Context

Agents can reach inktrace through shell commands or through MCP tools. People,
scripts and hooks need a command line either way.

## Decision

Build `remember`, `recall` and `forget` as CLI commands first. Add an MCP server
later as a second thin layer over the same core package. Memories are saved
explicitly, not captured from transcripts.

## Consequences

- The core can be used and tested without an agent.
- Until MCP exists, agents depend on instructions telling them to run the CLI.
- Agents that cannot run shell commands must wait for MCP.
