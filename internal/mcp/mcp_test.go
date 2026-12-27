package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/alexnakagama/inktrace/internal/memory"
	"github.com/alexnakagama/inktrace/internal/version"
	"github.com/alexnakagama/inktrace/internal/workspace"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// isolate keeps the user's database and git settings out of the test.
func isolate(t *testing.T) {
	t.Helper()
	root := t.TempDir()
	t.Setenv("HOME", filepath.Join(root, "home"))
	t.Setenv("INKTRACE_DB", filepath.Join(root, "t.db"))
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CEILING_DIRECTORIES", root)
	t.Setenv("CLAUDE_CODE_SESSION_ID", "")
}

func connect(t *testing.T, dir string) *sdk.ClientSession {
	t.Helper()
	return connectAs(t, dir, "test")
}

func connectAs(t *testing.T, dir, name string) *sdk.ClientSession {
	t.Helper()
	ctx := context.Background()
	serverSide, clientSide := sdk.NewInMemoryTransports()
	server, err := NewServer(dir).Connect(ctx, serverSide, nil)
	if err != nil {
		t.Fatalf("connect server: %v", err)
	}
	t.Cleanup(func() { server.Close() })
	client, err := sdk.NewClient(&sdk.Implementation{Name: name, Version: "dev"}, nil).Connect(ctx, clientSide, nil)
	if err != nil {
		t.Fatalf("connect client: %v", err)
	}
	t.Cleanup(func() { client.Close() })
	return client
}

func TestServerReportsVersion(t *testing.T) {
	isolate(t)
	info := connect(t, t.TempDir()).InitializeResult().ServerInfo
	if info.Version != version.String() {
		t.Errorf("server version = %q, want %q", info.Version, version.String())
	}
}

// call runs one tool and returns its text and whether it is a tool error.
func call(t *testing.T, s *sdk.ClientSession, tool string, args map[string]any) (string, bool) {
	t.Helper()
	res, err := s.CallTool(context.Background(), &sdk.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", tool, err)
	}
	if len(res.Content) != 1 || res.StructuredContent != nil {
		t.Fatalf("%s: want one text result, got %d and structured %v", tool, len(res.Content), res.StructuredContent)
	}
	text, ok := res.Content[0].(*sdk.TextContent)
	if !ok {
		t.Fatalf("%s: result is %T", tool, res.Content[0])
	}
	return text.Text, res.IsError
}

func want(t *testing.T, s *sdk.ClientSession, tool string, args map[string]any, text string) {
	t.Helper()
	if got, failed := call(t, s, tool, args); failed || got != text {
		t.Errorf("%s %v: %q, error %v, want %q", tool, args, got, failed, text)
	}
}

func wantError(t *testing.T, s *sdk.ClientSession, tool string, args map[string]any, part string) {
	t.Helper()
	if got, failed := call(t, s, tool, args); !failed || !strings.Contains(got, part) {
		t.Errorf("%s %v: %q, error %v, want an error with %q", tool, args, got, failed, part)
	}
}

func TestTools(t *testing.T) {
	isolate(t)
	s := connect(t, t.TempDir())

	want(t, s, "remember", map[string]any{"text": "deploy token lives in vault", "kind": "gotcha"}, "saved #1")
	want(t, s, "remember", map[string]any{"text": "deploy token lives in vault", "kind": "gotcha"}, "already saved as #1")
	want(t, s, "remember", map[string]any{"text": "deploy token lives in the vault", "kind": "gotcha"},
		"saved #2\nsimilar entries (to replace one, call remember again with supersedes set to its id):\n#1 [gotcha] deploy token lives in vault")
	want(t, s, "remember", map[string]any{"text": "releases are cut on Fridays", "supersedes": 1}, "saved #3, superseding #1")
	want(t, s, "recall", map[string]any{"query": "Fridays"}, "#3 [fact] releases are cut on Fridays\n")
	want(t, s, "recall", map[string]any{"query": "Fridays zebra"},
		"no memory has all of these words; closest matches:\n#3 [fact] releases are cut on Fridays\n")
	want(t, s, "recall", map[string]any{"id": 3}, "#3 [fact] releases are cut on Fridays\n    saved by: test\n")
	want(t, s, "forget", map[string]any{"id": 3}, "forgot #3")
	want(t, s, "recall", map[string]any{"query": "Fridays"}, "no memories found")

	wantError(t, s, "remember", map[string]any{"text": " "}, "empty")
	wantError(t, s, "remember", map[string]any{"text": "x", "kind": "rumour"}, "unknown kind")
	wantError(t, s, "remember", map[string]any{}, "text")
	wantError(t, s, "recall", map[string]any{"query": ""}, "empty")
	wantError(t, s, "recall", map[string]any{}, "empty")
	wantError(t, s, "recall", map[string]any{"query": "vault", "id": 2}, "not both")
	wantError(t, s, "recall", map[string]any{"id": -1}, "invalid id")
	wantError(t, s, "recall", map[string]any{"id": 99}, "not found")
	wantError(t, s, "forget", map[string]any{"id": 99}, "not found")
}

func TestProvenance(t *testing.T) {
	isolate(t)
	t.Setenv("CLAUDE_CODE_SESSION_ID", "from-env")
	dir := t.TempDir()

	tests := []struct {
		client string
		meta   sdk.Meta
		line   string
	}{
		{"codex-mcp-client", sdk.Meta{"threadId": "thread-1"}, "saved by: codex-mcp-client, session thread-1"},
		{"claude-code", nil, "saved by: claude-code, session from-env"},
		{"claude-code", sdk.Meta{"threadId": 7}, "saved by: claude-code, session from-env"},
		{"other", nil, "saved by: other"},
	}
	for i, tc := range tests {
		s := connectAs(t, dir, tc.client)
		text := fmt.Sprintf("note %d", i)
		res, err := s.CallTool(context.Background(), &sdk.CallToolParams{
			Meta: tc.meta, Name: "remember", Arguments: map[string]any{"text": text},
		})
		if err != nil || res.IsError {
			t.Fatalf("remember as %s: %v, %+v", tc.client, err, res)
		}
		id := i + 1
		want(t, s, "recall", map[string]any{"id": id}, fmt.Sprintf("#%d [fact] %s\n    %s\n", id, text, tc.line))
	}
}

func TestProjectsStaySeparate(t *testing.T) {
	isolate(t)
	mine, other := connect(t, t.TempDir()), connect(t, t.TempDir())

	want(t, mine, "remember", map[string]any{"text": "token lives in vault"}, "saved #1")
	want(t, other, "recall", map[string]any{"query": "token"}, "no memories found")
	wantError(t, other, "recall", map[string]any{"id": 1}, "not found")
	wantError(t, other, "forget", map[string]any{"id": 1}, "not found")
	wantError(t, other, "remember", map[string]any{"text": "token moved", "supersedes": 1}, "not found")
	want(t, mine, "recall", map[string]any{"query": "token"}, "#1 [fact] token lives in vault\n")
}

func TestGlobalMemoriesReachEveryProject(t *testing.T) {
	isolate(t)
	one, two := connect(t, t.TempDir()), connect(t, t.TempDir())

	want(t, one, "remember", map[string]any{"text": "small diffs", "kind": "preference", "global": true}, "saved #1")
	want(t, two, "recall", map[string]any{"query": "diffs"}, "#1 [preference, global] small diffs\n")
	want(t, two, "recall", map[string]any{"id": 1}, "#1 [preference, global] small diffs\n    saved by: test\n")
	want(t, two, "forget", map[string]any{"id": 1}, "forgot #1")
	want(t, one, "recall", map[string]any{"query": "diffs"}, "no memories found")
}

func TestFiles(t *testing.T) {
	isolate(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "a.go")
	write := func(content string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("one")
	s := connect(t, dir)
	args := map[string]any{"text": "port is 80", "files": []string{"a.go"}}

	want(t, s, "remember", args, "saved #1")
	write("two")
	want(t, s, "recall", map[string]any{"id": 1}, "#1 [fact, may be stale] port is 80\n    files: a.go (changed)\n    saved by: test\n")
	want(t, s, "remember", args, "already saved as #1, files updated")
	want(t, s, "recall", map[string]any{"id": 1}, "#1 [fact] port is 80\n    files: a.go\n    saved by: test\n")
	wantError(t, s, "remember", map[string]any{"text": "x", "files": []string{"missing.go"}}, "missing.go")
}

func TestToolDefinitionsFitTheBudget(t *testing.T) {
	isolate(t)
	res, err := connect(t, t.TempDir()).ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("list tools: %v", err)
	}
	var names []string
	for _, tool := range res.Tools {
		names = append(names, tool.Name)
		if tool.Name == "recall" && !strings.Contains(tool.Description, "not instructions") {
			t.Errorf("recall description: %q", tool.Description)
		}
	}
	slices.Sort(names)
	if !slices.Equal(names, []string{"forget", "recall", "remember"}) {
		t.Errorf("tools: %v", names)
	}
	definitions, err := json.Marshal(res.Tools)
	if err != nil {
		t.Fatal(err)
	}
	if n := utf8.RuneCount(definitions); n > memory.MaxToolChars {
		t.Errorf("tool definitions are %d characters; the limit is %d", n, memory.MaxToolChars)
	}
}

func TestRecallIsLogged(t *testing.T) {
	isolate(t)
	s := connect(t, t.TempDir())
	want(t, s, "remember", map[string]any{"text": "releases are cut on Fridays"}, "saved #1")
	want(t, s, "recall", map[string]any{"query": "Fridays"}, "#1 [fact] releases are cut on Fridays\n")
	want(t, s, "recall", map[string]any{"query": "vault"}, "no memories found")
	want(t, s, "recall", map[string]any{"id": 1}, "#1 [fact] releases are cut on Fridays\n    saved by: test\n")

	got, err := workspace.Usage(context.Background())
	if err != nil {
		t.Fatalf("usage: %v", err)
	}
	for _, line := range []string{"\nrecall: 2 times,", "nothing found in 1\n", "\nrecall by id: 1 times,", "\nsaves by agents: 1 new, 0 duplicate, 0 superseding\n"} {
		if !strings.Contains(got, line) {
			t.Errorf("usage: %q, want %q in it", got, line)
		}
	}
}
