package setup

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var hookFiles = map[string]string{
	"claude": "claude-config/settings.json",
	"codex":  "codex-home/hooks.json",
}

func script(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+body), 0o700); err != nil {
		t.Fatal(err)
	}
}

func TestCheck(t *testing.T) {
	for _, agent := range Agents {
		t.Run(agent, func(t *testing.T) {
			dir := fake(t)
			path := filepath.Join(dir, hookFiles[agent])
			check := func(want Status) {
				t.Helper()
				got, err := Check(context.Background(), agent)
				if err != nil || got != want {
					t.Errorf("Check = %+v, %v; want %+v", got, err, want)
				}
			}

			check(Status{Installed: true, HookFile: path})
			for _, name := range []string{"claude-config", "codex-home", agent + "-added"} {
				if _, err := os.Stat(filepath.Join(dir, name)); !errors.Is(err, os.ErrNotExist) {
					t.Errorf("Stat(%s) = %v, want nothing written", name, err)
				}
			}

			if err := writeFile(path, []byte(newHookFile)); err != nil {
				t.Fatal(err)
			}
			check(Status{Installed: true, Hooked: true, HookFile: path})

			if err := os.WriteFile(filepath.Join(dir, agent+"-added"), nil, 0o600); err != nil {
				t.Fatal(err)
			}
			check(Status{Installed: true, Registered: true, Hooked: true, HookFile: path})

			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
			check(Status{Installed: true, Registered: true, HookFile: path})

			if err := os.Remove(filepath.Join(dir, agent)); err != nil {
				t.Fatal(err)
			}
			check(Status{})
		})
	}
}

func TestCheckErrors(t *testing.T) {
	for _, agent := range Agents {
		dir := fake(t)
		path := filepath.Join(dir, hookFiles[agent])
		if err := writeFile(path, []byte("{")); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "broken"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
		got, err := Check(context.Background(), agent)
		if want := (Status{Installed: true, HookFile: path}); got != want {
			t.Errorf("Check(%s) = %+v, want %+v", agent, got, want)
		}
		if err == nil || !strings.Contains(err.Error(), "boom") || !strings.Contains(err.Error(), path) {
			t.Errorf("Check(%s) = %v, want the server and the hook errors", agent, err)
		}
	}
}

func TestCheckHangs(t *testing.T) {
	dir := fake(t)
	old := checkTimeout
	checkTimeout = 100 * time.Millisecond
	t.Cleanup(func() { checkTimeout = old })

	// The sleep outlives the shell and holds the output pipe.
	script(t, dir, "claude", "/bin/sleep 30\n")
	start := time.Now()
	_, err := Check(context.Background(), "claude")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Check = %v, want a timeout", err)
	}

	checkTimeout = old
	script(t, dir, "claude", "/bin/sleep 30 &\n")
	got, err := Check(context.Background(), "claude")
	if err != nil || !got.Registered {
		t.Errorf("Check = %+v, %v; want registered", got, err)
	}
	if took := time.Since(start); took > 10*time.Second {
		t.Errorf("took %s", took)
	}
}

func TestCheckUnknownAgent(t *testing.T) {
	fake(t)
	if _, err := Check(context.Background(), "cursor"); !errors.Is(err, ErrUnknownAgent) {
		t.Errorf("Check = %v, want ErrUnknownAgent", err)
	}
}

func TestBinary(t *testing.T) {
	dir := fake(t)
	want := filepath.Join(dir, "inktrace")

	script(t, dir, "inktrace", `[ "$1" = version ] && echo "inktrace v1.2.3"; echo warning >&2`)
	path, version, err := Binary(context.Background())
	if err != nil || path != want || version != "v1.2.3" {
		t.Errorf("Binary = %q, %q, %v", path, version, err)
	}

	for body, message := range map[string]string{
		"echo boom >&2; exit 1\n": "boom",
		"":                        "printed nothing",
	} {
		script(t, dir, "inktrace", body)
		path, _, err := Binary(context.Background())
		if path != want || err == nil || !strings.Contains(err.Error(), message) {
			t.Errorf("Binary = %q, %v; want %q", path, err, message)
		}
	}

	if err := os.Remove(want); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Binary(context.Background()); err == nil {
		t.Error("Binary without inktrace succeeded")
	}
}
