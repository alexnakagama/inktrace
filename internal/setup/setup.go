package setup

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// ErrUnknownAgent is returned for an agent that setup cannot connect.
var ErrUnknownAgent = errors.New("unknown agent")

// Result says what Run changed. False means it was already there.
type Result struct {
	Registered bool // the MCP server
	HookAdded  bool
	HookFile   string
}

type agentConfig struct {
	dirEnv, dir, hookFile string
	register              func(context.Context) (added bool, err error)
}

var agents = map[string]agentConfig{
	"claude": {"CLAUDE_CONFIG_DIR", ".claude", "settings.json", registerClaude},
	"codex":  {"CODEX_HOME", ".codex", "hooks.json", registerCodex},
}

// hookPath is the file the agent reads its hooks from.
func (config agentConfig) hookPath() (string, error) {
	dir := os.Getenv(config.dirEnv)
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		dir = filepath.Join(home, config.dir)
	}
	return filepath.Join(dir, config.hookFile), nil
}

// Run registers the MCP server with agent, "claude" or "codex", and adds the
// session-start digest hook. It is safe to run again.
func Run(ctx context.Context, agent string) (Result, error) {
	config, ok := agents[agent]
	if !ok {
		return Result{}, fmt.Errorf("%w: %q", ErrUnknownAgent, agent)
	}
	if _, err := exec.LookPath(agent); err != nil {
		return Result{}, fmt.Errorf("%s is not on PATH: %w", agent, err)
	}
	// Both the server and the hook run it by name.
	if _, err := exec.LookPath("inktrace"); err != nil {
		return Result{}, fmt.Errorf("inktrace is not on PATH; run `go install ./cmd/inktrace` "+
			"and add Go's bin folder to PATH: %w", err)
	}

	// The hook file is checked before anything changes.
	path, err := config.hookPath()
	if err != nil {
		return Result{}, err
	}
	doc, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return Result{}, err
	}
	doc, changed, err := addHook(doc)
	if err != nil {
		return Result{}, fmt.Errorf("%s: %w", path, err)
	}

	added, err := config.register(ctx)
	if err != nil {
		return Result{}, err
	}
	if changed {
		if err := writeFile(path, doc); err != nil {
			return Result{}, fmt.Errorf("the MCP server is registered, but the hook was not added: %w", err)
		}
	}
	return Result{Registered: added, HookAdded: changed, HookFile: path}, nil
}

func registerClaude(ctx context.Context) (bool, error) {
	out, err := command(ctx, "claude", "mcp", "add", "--scope", "user", "inktrace", "--", "inktrace", "mcp")
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 && strings.Contains(out, "already exists") {
		return false, nil
	}
	return err == nil, err
}

// registerCodex looks first: `codex mcp add` would rewrite an existing entry
// and drop its other settings.
func registerCodex(ctx context.Context) (bool, error) {
	out, err := command(ctx, "codex", "mcp", "get", "inktrace", "--json")
	if err == nil {
		return false, nil
	}
	if !strings.Contains(out, "No MCP server named") {
		return false, err
	}
	_, err = command(ctx, "codex", "mcp", "add", "inktrace", "--", "inktrace", "mcp")
	return err == nil, err
}

// command runs an agent's CLI and returns what it printed, which the error of a
// failed run repeats.
func command(ctx context.Context, name string, args ...string) (string, error) {
	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	if err != nil {
		err = commandError(name, args, out, err)
	}
	return string(out), err
}

func commandError(name string, args []string, out []byte, err error) error {
	return fmt.Errorf("%s %s: %w\n%s", name, strings.Join(args, " "), err, strings.TrimSpace(string(out)))
}
