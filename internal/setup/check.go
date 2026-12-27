package setup

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"strings"
	"time"
)

// Agents are the agents inktrace can connect, in the order to report them.
var Agents = []string{"claude", "codex"}

// Status says how much of the connection to an agent is there.
type Status struct {
	Installed  bool // the agent's CLI is on PATH
	Registered bool // the MCP server
	Hooked     bool // the session-start digest hook
	HookFile   string
}

// A check must not hang on a program that does: claude starts the MCP server to
// see whether it answers. The delay is for a grandchild that keeps the output
// pipe open after the program itself is gone.
var checkTimeout = 20 * time.Second

const checkWaitDelay = time.Second

// Check reports how agent, "claude" or "codex", is connected. It writes
// nothing. An agent that is not on PATH gives a zero Status.
func Check(ctx context.Context, agent string) (Status, error) {
	config, ok := agents[agent]
	if !ok {
		return Status{}, fmt.Errorf("%w: %q", ErrUnknownAgent, agent)
	}
	if _, err := exec.LookPath(agent); err != nil {
		return Status{}, nil
	}
	status := Status{Installed: true}

	registered, serverErr := checkServer(ctx, agent)
	status.Registered = registered

	var hookErr error
	status.HookFile, status.Hooked, hookErr = checkHook(config)
	return status, errors.Join(serverErr, hookErr)
}

// checkServer asks only whether the server exists, not whether it answers.
func checkServer(ctx context.Context, agent string) (bool, error) {
	args := []string{"mcp", "get", "inktrace"}
	if agent == "codex" {
		args = append(args, "--json")
	}
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, agent, args...)
	cmd.WaitDelay = checkWaitDelay
	out, err := cmd.CombinedOutput()
	switch {
	// ErrWaitDelay is only returned when the program itself succeeded.
	case err == nil || errors.Is(err, exec.ErrWaitDelay):
		return true, nil
	case ctx.Err() != nil:
		err = ctx.Err()
	case strings.Contains(string(out), "No MCP server named"):
		return false, nil
	}
	return false, commandError(agent, args, out, err)
}

func checkHook(config agentConfig) (path string, hooked bool, err error) {
	path, err = config.hookPath()
	if err != nil {
		return "", false, err
	}
	doc, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return path, false, err
	}
	_, changed, err := addHook(doc)
	if err != nil {
		return path, false, fmt.Errorf("%s: %w", path, err)
	}
	return path, !changed, nil
}

// Binary finds the inktrace on PATH, which is the one agents run, and asks its
// version. The path is returned even when running it fails.
func Binary(ctx context.Context) (path, version string, err error) {
	path, err = exec.LookPath("inktrace")
	if err != nil {
		return "", "", fmt.Errorf("inktrace is not on PATH: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "version")
	cmd.WaitDelay = checkWaitDelay
	out, err := cmd.Output()
	if err != nil && !errors.Is(err, exec.ErrWaitDelay) {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			out = append(out, exit.Stderr...)
		}
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		return path, "", commandError(path, []string{"version"}, out, err)
	}
	version = strings.TrimPrefix(strings.TrimSpace(string(out)), "inktrace ")
	if version == "" {
		return path, "", fmt.Errorf("%s version printed nothing", path)
	}
	return path, version, nil
}
