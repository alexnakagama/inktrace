package setup

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const newHookFile = `{
  "hooks": {
    "SessionStart": [
      {
        "matcher": "startup|clear|compact",
        "hooks": [
          {
            "type": "command",
            "command": "inktrace digest",
            "timeout": 10
          }
        ]
      }
    ]
  }
}
`

func TestAddHook(t *testing.T) {
	for _, doc := range []string{"", " \n", "{}"} {
		out, changed, err := addHook([]byte(doc))
		if err != nil || !changed || string(out) != newHookFile {
			t.Errorf("addHook(%q) = %s, %v, %v", doc, out, changed, err)
		}
	}
}

func TestAddHookKeepsContent(t *testing.T) {
	doc := `{"zeta":"a <b> & c","hooks":{"Stop":[],"SessionStart":[{"hooks":[{"type":"command","command":"other > x"}]}]},"alpha":{"y":1.50,"b":null}}`
	want := `{
  "zeta": "a <b> & c",
  "hooks": {
    "Stop": [],
    "SessionStart": [
      {
        "hooks": [
          {
            "type": "command",
            "command": "other > x"
          }
        ]
      },
      {
        "matcher": "startup|clear|compact",
        "hooks": [
          {
            "type": "command",
            "command": "inktrace digest",
            "timeout": 10
          }
        ]
      }
    ]
  },
  "alpha": {
    "y": 1.50,
    "b": null
  }
}
`
	out, changed, err := addHook([]byte(doc))
	if err != nil || !changed || string(out) != want {
		t.Errorf("addHook = %s, %v, %v; want %s", out, changed, err, want)
	}
}

func TestAddHookPresent(t *testing.T) {
	doc := []byte(`{"hooks":{"SessionStart":[{"hooks":[{"type":"command","command":"/usr/bin/inktrace digest 2>/dev/null"}]}]}}`)
	out, changed, err := addHook(doc)
	if err != nil || changed || !bytes.Equal(out, doc) {
		t.Errorf("addHook = %s, %v, %v", out, changed, err)
	}
}

func TestRemoveHook(t *testing.T) {
	doc := `{
  "zeta": "a <b> & c",
  "alpha": {
    "y": 1.50
  }
}
`
	added, _, err := addHook([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	const digest = `{"type":"command","command":"inktrace digest"}`
	const other = `{"type":"command","command":"other > x"}`
	for _, test := range []struct{ name, doc, want string }{
		{"added", string(added), doc},
		{"new file", newHookFile, "{}\n"},
		{
			"shared group",
			`{"hooks":{"SessionStart":[{"matcher":"startup","hooks":[` + digest + `,` + other + `]}],"Stop":[]}}`,
			`{"hooks":{"SessionStart":[{"matcher":"startup","hooks":[` + other + `]}],"Stop":[]}}`,
		},
		{
			"two digest hooks",
			`{"hooks":{"SessionStart":[{"hooks":[` + digest + `]},{"hooks":[]},{"hooks":[` + digest + `]}]}}`,
			`{"hooks":{"SessionStart":[{"hooks":[]}]}}`,
		},
		{
			"repeated keys",
			`{"hooks":{},"hooks":{"SessionStart":[],"SessionStart":[{"hooks":[` + digest + `]}]}}`,
			`{}`,
		},
	} {
		want := test.want
		if !strings.HasSuffix(want, "\n") {
			var indented bytes.Buffer
			if err := json.Indent(&indented, []byte(want), "", "  "); err != nil {
				t.Fatal(err)
			}
			want = indented.String() + "\n"
		}
		out, changed, err := removeHook([]byte(test.doc))
		if err != nil || !changed || string(out) != want {
			t.Errorf("%s: removeHook = %s, %v, %v; want %s", test.name, out, changed, err, want)
		}
	}
}

func TestRemoveHookAbsent(t *testing.T) {
	for _, doc := range []string{
		"",
		" \n",
		`{}`,
		`{"hooks":{}}`,
		`{"hooks":{"SessionStart":[]}}`,
		`{"hooks":{"SessionStart":[null,{},{"hooks":[]},{"hooks":[{"command":"other"}]}]}}`,
	} {
		out, changed, err := removeHook([]byte(doc))
		if err != nil || changed || string(out) != doc {
			t.Errorf("removeHook(%q) = %s, %v, %v", doc, out, changed, err)
		}
	}
}

func TestAddHookRejects(t *testing.T) {
	for _, doc := range []string{
		`{`,
		`{} {}`,
		`{}x`,
		`[]`,
		`null`,
		`{"hooks":[]}`,
		`{"hooks":null}`,
		`{"hooks":{"SessionStart":{}}}`,
		`{"hooks":{"SessionStart":null}}`,
		`{"hooks":{"SessionStart":[1]}}`,
		`{"hooks":{"SessionStart":[{"hooks":{}}]}}`,
		`{"hooks":{"SessionStart":[{"hooks":[{"command":1}]}]}}`,
	} {
		if out, changed, err := addHook([]byte(doc)); err == nil || changed || out != nil {
			t.Errorf("addHook(%q) = %s, %v, %v; want an error", doc, out, changed, err)
		}
		if out, changed, err := removeHook([]byte(doc)); err == nil || changed || out != nil {
			t.Errorf("removeHook(%q) = %s, %v, %v; want an error", doc, out, changed, err)
		}
	}
}

func TestWriteFile(t *testing.T) {
	check := func(path, content string, mode fs.FileMode) {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if string(data) != content || info.Mode().Perm() != mode {
			t.Errorf("%s = %q, %o; want %q, %o", path, data, info.Mode().Perm(), content, mode)
		}
	}
	write := func(path, content string) {
		t.Helper()
		if err := writeFile(path, []byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	dir := t.TempDir()

	path := filepath.Join(dir, "new", "hooks.json")
	write(path, "one")
	check(path, "one", 0o600)
	if info, err := os.Stat(filepath.Dir(path)); err != nil || info.Mode().Perm() != 0o700 {
		t.Errorf("Stat(folder) = %v, %v; want mode 700", info, err)
	}

	if err := os.Chmod(path, 0o664); err != nil {
		t.Fatal(err)
	}
	write(path, "two")
	check(path, "two", 0o664)

	// A relative link and one whose target does not exist yet.
	for link, target := range map[string]string{
		"link":     filepath.Join("new", "hooks.json"),
		"dangling": filepath.Join(dir, "other", "hooks.json"),
	} {
		link = filepath.Join(dir, link)
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}
		write(link, "three")
		if got, err := os.Readlink(link); err != nil || got != target {
			t.Errorf("Readlink(%s) = %q, %v; want %q", link, got, err, target)
		}
	}
	check(path, "three", 0o664)
	check(filepath.Join(dir, "other", "hooks.json"), "three", 0o600)

	left, err := filepath.Glob(filepath.Join(dir, "*", "*.tmp"))
	if err != nil || len(left) != 0 {
		t.Errorf("temporary files left: %v, %v", left, err)
	}
}
