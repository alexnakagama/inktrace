package memory

import (
	"bytes"
	"reflect"
	"strings"
	"testing"

	"github.com/alexnakagama/inktrace/internal/project"
)

func validExport() Export {
	return Export{
		Format:  ExportFormat,
		Version: ExportVersion,
		Global: []ExportedMemory{
			{UID: "g1", Kind: KindFact, Content: "use <tabs> & spaces", CreatedAt: 1},
		},
		Projects: []ExportedProject{{
			Aliases: []project.Alias{{Kind: project.KindPath, Value: "/src/a"}, {Kind: project.KindOrigin, Value: "host:a"}},
			Memories: []ExportedMemory{
				{
					UID: "p1", Kind: "decision", Content: "port is 80", Agent: "a", Session: "s", Commit: "abc1234",
					Files:     []File{{Path: "x/y.go", Hash: strings.Repeat("a", 64)}, {Path: "z.go"}},
					CreatedAt: 2, Superseded: true, SupersededBy: "p2", SupersededAt: 3,
				},
				{UID: "p2", Kind: KindFact, Content: "port is 8080", CreatedAt: 3},
			},
		}},
	}
}

func encode(t *testing.T, e Export) string {
	t.Helper()
	var out bytes.Buffer
	if err := e.Encode(&out); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func TestExportRoundTrip(t *testing.T) {
	text := encode(t, validExport())
	for _, want := range []string{`"format": "inktrace-export"`, `"created_at": 2`, `"superseded_by": "p2"`,
		`"kind": "origin"`, `"path": "x/y.go"`, `<tabs> &`} {
		if !strings.Contains(text, want) {
			t.Errorf("no %s in:\n%s", want, text)
		}
	}
	got, err := DecodeExport(strings.NewReader(text))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, validExport()) {
		t.Errorf("got %+v", got)
	}
}

func TestExportDecodeCleans(t *testing.T) {
	e := validExport()
	e.Global[0].Content = "  padded \n"
	e.Global[0].Agent = "two\nlines"
	e.Global[0].Session = strings.Repeat("s", sourceChars+1)
	got, err := DecodeExport(strings.NewReader(encode(t, e)))
	if err != nil {
		t.Fatal(err)
	}
	if m := got.Global[0]; m.Content != "padded" || m.Agent != "two lines" || len(m.Session) != sourceChars {
		t.Errorf("got %+v", m)
	}
}

func TestExportRejectsFile(t *testing.T) {
	text := encode(t, validExport())
	for name, tc := range map[string]struct{ input, want string }{
		"not JSON":      {"nope", "invalid character"},
		"other format":  {`{"format":"other","version":1}`, "not an inktrace export"},
		"newer version": {`{"format":"inktrace-export","version":2,"global":"changed"}`, "newer"},
		"no version":    {`{"format":"inktrace-export"}`, "invalid format version"},
		"trailing data": {text + "{}", "after top-level value"},
		"invalid UTF-8": {strings.Replace(text, "tabs", "\xff", 1), "UTF-8"},
	} {
		_, err := DecodeExport(strings.NewReader(tc.input))
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want %q", name, err, tc.want)
		}
	}
}

func TestExportRejectsEntry(t *testing.T) {
	long := strings.Repeat("a", 65)
	for name, tc := range map[string]struct {
		change func(e *Export, global, entry *ExportedMemory, p *ExportedProject)
		want   string
	}{
		"empty uid":    {func(_ *Export, g, _ *ExportedMemory, _ *ExportedProject) { g.UID = "" }, `uid ""`},
		"long uid":     {func(_ *Export, g, _ *ExportedMemory, _ *ExportedProject) { g.UID = long }, long},
		"repeated uid": {func(_ *Export, g, _ *ExportedMemory, _ *ExportedProject) { g.UID = "p1" }, `"p1": used twice`},
		"empty text":   {func(_ *Export, _, m *ExportedMemory, _ *ExportedProject) { m.Content = " " }, `"p1": memory is empty`},
		"long text": {func(_ *Export, _, m *ExportedMemory, _ *ExportedProject) {
			m.Content = strings.Repeat("a", MaxContentChars+1)
		}, `"p1": memory is 601`},
		"kind":            {func(_ *Export, _, m *ExportedMemory, _ *ExportedProject) { m.Kind = "" }, `"p1": unknown kind`},
		"no time":         {func(_ *Export, _, m *ExportedMemory, _ *ExportedProject) { m.CreatedAt = 0 }, `"p1": no creation`},
		"negative time":   {func(_ *Export, _, m *ExportedMemory, _ *ExportedProject) { m.SupersededAt = -1 }, `"p1": negative`},
		"commit":          {func(_ *Export, _, m *ExportedMemory, _ *ExportedProject) { m.Commit = "HEAD" }, `"p1": commit`},
		"long commit":     {func(_ *Export, _, m *ExportedMemory, _ *ExportedProject) { m.Commit = long }, `"p1": commit`},
		"too many files":  {func(_ *Export, _, m *ExportedMemory, _ *ExportedProject) { m.Files = make([]File, maxFiles+1) }, `"p1": 6 files`},
		"parent path":     {func(_ *Export, _, m *ExportedMemory, _ *ExportedProject) { m.Files[0].Path = "../x" }, "outside the project"},
		"absolute path":   {func(_ *Export, _, m *ExportedMemory, _ *ExportedProject) { m.Files[0].Path = "/etc/passwd" }, "outside the project"},
		"control in path": {func(_ *Export, _, m *ExportedMemory, _ *ExportedProject) { m.Files[0].Path = "a\nb" }, "control"},
		"long path":       {func(_ *Export, _, m *ExportedMemory, _ *ExportedProject) { m.Files[0].Path = strings.Repeat("a", 201) }, "longer than"},
		"repeated path":   {func(_ *Export, _, m *ExportedMemory, _ *ExportedProject) { m.Files[1].Path = "x/y.go" }, "twice"},
		"hash":            {func(_ *Export, _, m *ExportedMemory, _ *ExportedProject) { m.Files[0].Hash = "abc" }, "invalid hash"},
		"global files":    {func(_ *Export, g, _ *ExportedMemory, _ *ExportedProject) { g.Files = []File{{Path: "a"}} }, `"g1": a global`},
		"global commit":   {func(_ *Export, g, _ *ExportedMemory, _ *ExportedProject) { g.Commit = "abc" }, `"g1": a global`},
		"global by project": {func(_ *Export, g, _ *ExportedMemory, _ *ExportedProject) {
			g.Superseded, g.SupersededBy = true, "p2"
		}, `"g1": a global`},
		"no alias":    {func(_ *Export, _, _ *ExportedMemory, p *ExportedProject) { p.Aliases = nil }, "no alias"},
		"alias kind":  {func(_ *Export, _, _ *ExportedMemory, p *ExportedProject) { p.Aliases[0].Kind = "url" }, "unknown alias kind"},
		"empty alias": {func(_ *Export, _, _ *ExportedMemory, p *ExportedProject) { p.Aliases[0].Value = "" }, "empty path alias"},
		"two origins": {func(_ *Export, _, _ *ExportedMemory, p *ExportedProject) {
			p.Aliases = append(p.Aliases, project.Alias{Kind: project.KindOrigin, Value: "host:b"})
		}, "more than one origin"},
	} {
		e := validExport()
		tc.change(&e, &e.Global[0], &e.Projects[0].Memories[0], &e.Projects[0])
		_, err := DecodeExport(strings.NewReader(encode(t, e)))
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want %q", name, err, tc.want)
		}
	}
}
