package setup

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The fakes may only use shell builtins: PATH holds nothing else.
const (
	fakeClaude = `#!/bin/sh
echo "claude $*" >> "$FAKE_DIR/log"
if [ -e "$FAKE_DIR/broken" ]; then echo "boom"; exit 1; fi
if [ "$2" = get ]; then
	[ -e "$FAKE_DIR/claude-added" ] && exit 0
	echo 'No MCP server named "inktrace".' >&2
	exit 1
fi
if [ "$2" = remove ]; then
	if [ ! -e "$FAKE_DIR/claude-added" ]; then
		echo 'No MCP server named "inktrace" in user config' >&2
		exit 1
	fi
	/bin/rm "$FAKE_DIR/claude-added"
	exit 0
fi
if [ -e "$FAKE_DIR/claude-added" ]; then
	echo "MCP server inktrace already exists in user config" >&2
	exit 1
fi
: > "$FAKE_DIR/claude-added"
`
	fakeCodex = `#!/bin/sh
echo "codex $*" >> "$FAKE_DIR/log"
if [ -e "$FAKE_DIR/broken" ]; then echo "boom"; exit 1; fi
case "$2" in
get)
	[ -e "$FAKE_DIR/codex-added" ] && exit 0
	echo "Error: No MCP server named 'inktrace' found." >&2
	exit 1 ;;
add) : > "$FAKE_DIR/codex-added" ;;
remove)
	if [ -e "$FAKE_DIR/codex-added" ]; then
		/bin/rm "$FAKE_DIR/codex-added"
	else
		echo "No MCP server named 'inktrace' found."
	fi ;;
esac
`
)

const (
	claudeAdd = "claude mcp add --scope user inktrace -- inktrace mcp\n"
	codexGet  = "codex mcp get inktrace --json\n"
	codexAdd  = "codex mcp add inktrace -- inktrace mcp\n"

	claudeRemove = "claude mcp remove --scope user inktrace\n"
	codexRemove  = "codex mcp remove inktrace\n"
)

// fake makes a temporary folder of fake programs the whole PATH and points
// every config folder away from the user's.
func fake(t *testing.T) (dir string) {
	t.Helper()
	dir = t.TempDir()
	for name, script := range map[string]string{
		"claude":   fakeClaude,
		"codex":    fakeCodex,
		"inktrace": "#!/bin/sh\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir)
	t.Setenv("FAKE_DIR", dir)
	t.Setenv("HOME", filepath.Join(dir, "home"))
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(dir, "claude-config"))
	t.Setenv("CODEX_HOME", filepath.Join(dir, "codex-home"))
	return dir
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	return string(data)
}

func TestRun(t *testing.T) {
	for _, tc := range []struct {
		agent, hookFile, firstLog, secondLog string
	}{
		{"claude", "claude-config/settings.json", claudeAdd, claudeAdd},
		{"codex", "codex-home/hooks.json", codexGet + codexAdd, codexGet},
	} {
		t.Run(tc.agent, func(t *testing.T) {
			dir := fake(t)
			path := filepath.Join(dir, tc.hookFile)
			log := filepath.Join(dir, "log")

			got, err := Run(context.Background(), tc.agent)
			if want := (Result{true, true, path}); err != nil || got != want {
				t.Fatalf("first Run = %+v, %v; want %+v", got, err, want)
			}
			if file := readFile(t, path); file != newHookFile {
				t.Errorf("hook file = %s", file)
			}
			if calls := readFile(t, log); calls != tc.firstLog {
				t.Errorf("first calls = %q, want %q", calls, tc.firstLog)
			}

			got, err = Run(context.Background(), tc.agent)
			if want := (Result{false, false, path}); err != nil || got != want {
				t.Fatalf("second Run = %+v, %v; want %+v", got, err, want)
			}
			if file := readFile(t, path); file != newHookFile {
				t.Errorf("hook file after second Run = %s", file)
			}
			if calls, want := readFile(t, log), tc.firstLog+tc.secondLog; calls != want {
				t.Errorf("calls = %q, want %q", calls, want)
			}
		})
	}
}

func TestRunDefaultFolder(t *testing.T) {
	for agent, hookFile := range map[string]string{
		"claude": ".claude/settings.json",
		"codex":  ".codex/hooks.json",
	} {
		dir := fake(t)
		t.Setenv("CLAUDE_CONFIG_DIR", "")
		t.Setenv("CODEX_HOME", "")
		want := filepath.Join(dir, "home", hookFile)
		got, err := Run(context.Background(), agent)
		if err != nil || got.HookFile != want || readFile(t, want) != newHookFile {
			t.Errorf("Run(%s) = %+v, %v; want the hook in %s", agent, got, err, want)
		}
	}
}

func TestRunMissingBinary(t *testing.T) {
	for _, agent := range []string{"claude", "codex"} {
		for _, missing := range []string{agent, "inktrace"} {
			dir := fake(t)
			if err := os.Remove(filepath.Join(dir, missing)); err != nil {
				t.Fatal(err)
			}
			_, err := Run(context.Background(), agent)
			if err == nil || !strings.Contains(err.Error(), missing+" is not on PATH") {
				t.Errorf("Run(%s) without %s: %v", agent, missing, err)
			}
			if calls := readFile(t, filepath.Join(dir, "log")); calls != "" {
				t.Errorf("agent called without %s: %q", missing, calls)
			}
		}
	}
}

func TestRunMalformedHookFile(t *testing.T) {
	for agent, hookFile := range map[string]string{
		"claude": "claude-config/settings.json",
		"codex":  "codex-home/hooks.json",
	} {
		dir := fake(t)
		path := filepath.Join(dir, hookFile)
		if err := writeFile(path, []byte("{")); err != nil {
			t.Fatal(err)
		}
		_, err := Run(context.Background(), agent)
		if err == nil || !strings.Contains(err.Error(), path) {
			t.Errorf("Run(%s) = %v, want an error naming %s", agent, err, path)
		}
		if calls := readFile(t, filepath.Join(dir, "log")); calls != "" {
			t.Errorf("agent called: %q", calls)
		}
		if file := readFile(t, path); file != "{" {
			t.Errorf("hook file = %q", file)
		}
	}
}

func TestRunAgentFails(t *testing.T) {
	for agent, calls := range map[string]string{"claude": claudeAdd, "codex": codexGet} {
		dir := fake(t)
		if err := os.WriteFile(filepath.Join(dir, "broken"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
		got, err := Run(context.Background(), agent)
		if err == nil || !strings.Contains(err.Error(), "boom") || got != (Result{}) {
			t.Errorf("Run(%s) = %+v, %v; want the agent's output", agent, got, err)
		}
		if log := readFile(t, filepath.Join(dir, "log")); log != calls {
			t.Errorf("calls = %q, want %q", log, calls)
		}
		for _, name := range []string{"claude-config", "codex-home"} {
			if _, err := os.Stat(filepath.Join(dir, name)); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("Stat(%s) = %v, want nothing written", name, err)
			}
		}
	}
}

func TestRunHookWriteFails(t *testing.T) {
	dir := fake(t)
	config := filepath.Join(dir, "claude-config")
	if err := os.Mkdir(config, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(config, 0o700) })
	if os.Geteuid() == 0 {
		t.Skip("root can write to a read-only folder")
	}
	_, err := Run(context.Background(), "claude")
	if err == nil || !strings.Contains(err.Error(), "is registered, but the hook was not added") {
		t.Errorf("Run = %v", err)
	}
}

func TestRunUnknownAgent(t *testing.T) {
	fake(t)
	for _, agent := range []string{"", "cursor", "Claude"} {
		if _, err := Run(context.Background(), agent); !errors.Is(err, ErrUnknownAgent) {
			t.Errorf("Run(%q) = %v, want ErrUnknownAgent", agent, err)
		}
	}
}

func TestRemove(t *testing.T) {
	for _, tc := range []struct {
		agent, hookFile, removeLog string
	}{
		{"claude", "claude-config/settings.json", claudeRemove},
		{"codex", "codex-home/hooks.json", codexRemove},
	} {
		t.Run(tc.agent, func(t *testing.T) {
			dir := fake(t)
			path := filepath.Join(dir, tc.hookFile)
			log := filepath.Join(dir, "log")
			if _, err := Run(context.Background(), tc.agent); err != nil {
				t.Fatal(err)
			}
			// Removing needs no inktrace.
			if err := os.Remove(filepath.Join(dir, "inktrace")); err != nil {
				t.Fatal(err)
			}
			before := readFile(t, log)

			got, err := Remove(context.Background(), tc.agent)
			if want := (Removal{true, true, path}); err != nil || got != want {
				t.Fatalf("first Remove = %+v, %v; want %+v", got, err, want)
			}
			if file := readFile(t, path); file != "{}\n" {
				t.Errorf("hook file = %q", file)
			}

			got, err = Remove(context.Background(), tc.agent)
			if want := (Removal{false, false, path}); err != nil || got != want {
				t.Fatalf("second Remove = %+v, %v; want %+v", got, err, want)
			}
			if calls, want := readFile(t, log), before+tc.removeLog+tc.removeLog; calls != want {
				t.Errorf("calls = %q, want %q", calls, want)
			}
		})
	}
}

func TestRemoveNothingSetUp(t *testing.T) {
	for _, agent := range []string{"claude", "codex"} {
		dir := fake(t)
		got, err := Remove(context.Background(), agent)
		if err != nil || got.Unregistered || got.HookRemoved {
			t.Errorf("Remove(%s) = %+v, %v; want nothing removed", agent, got, err)
		}
		if _, err := os.Stat(got.HookFile); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("Stat(%s) = %v, want no file (in %s)", got.HookFile, err, dir)
		}
	}
}

func TestRemoveRefuses(t *testing.T) {
	for agent, hookFile := range map[string]string{
		"claude": "claude-config/settings.json",
		"codex":  "codex-home/hooks.json",
	} {
		// A malformed hook file fails before the agent is called.
		dir := fake(t)
		path := filepath.Join(dir, hookFile)
		if err := writeFile(path, []byte("{")); err != nil {
			t.Fatal(err)
		}
		_, err := Remove(context.Background(), agent)
		if err == nil || !strings.Contains(err.Error(), path) {
			t.Errorf("Remove(%s) = %v, want an error naming %s", agent, err, path)
		}
		if calls := readFile(t, filepath.Join(dir, "log")); calls != "" {
			t.Errorf("agent called: %q", calls)
		}

		// A failing agent leaves the hook file as it was.
		if err := writeFile(path, []byte(newHookFile)); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "broken"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
		got, err := Remove(context.Background(), agent)
		if err == nil || !strings.Contains(err.Error(), "boom") || got != (Removal{}) {
			t.Errorf("Remove(%s) = %+v, %v; want the agent's output", agent, got, err)
		}
		if file := readFile(t, path); file != newHookFile {
			t.Errorf("hook file = %q", file)
		}

		if err := os.Remove(filepath.Join(dir, agent)); err != nil {
			t.Fatal(err)
		}
		_, err = Remove(context.Background(), agent)
		if err == nil || !strings.Contains(err.Error(), agent+" is not on PATH") {
			t.Errorf("Remove(%s) without it: %v", agent, err)
		}
	}
	if _, err := Remove(context.Background(), "cursor"); !errors.Is(err, ErrUnknownAgent) {
		t.Errorf("Remove(cursor) = %v, want ErrUnknownAgent", err)
	}
}

func TestRemoveHookWriteFails(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can write to a read-only folder")
	}
	dir := fake(t)
	config := filepath.Join(dir, "claude-config")
	if err := writeFile(filepath.Join(config, "settings.json"), []byte(newHookFile)); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(config, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(config, 0o700) })
	_, err := Remove(context.Background(), "claude")
	if err == nil || !strings.Contains(err.Error(), "is removed, but the hook was not") {
		t.Errorf("Remove = %v", err)
	}
}
