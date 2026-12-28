// Package cli translates command line arguments into core calls.
package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/alexnakagama/inktrace/internal/mcp"
	"github.com/alexnakagama/inktrace/internal/memory"
	"github.com/alexnakagama/inktrace/internal/setup"
	"github.com/alexnakagama/inktrace/internal/version"
	"github.com/alexnakagama/inktrace/internal/workspace"
)

const usage = `inktrace: shared memory for AI coding agents

Usage:
  inktrace remember [--kind decision|fact|preference|gotcha] [--global] [--supersedes ID]
                    [--file PATH]... "text"
  inktrace recall "words"
  inktrace recall --id ID
  inktrace recall --all-projects "words"    search every project, naming each one
  inktrace recall --all-projects --id ID
  inktrace list [--kind KIND] [--stale]
      list every memory of this project, newest first; --stale keeps only those
      whose files changed
  inktrace confirm ID    say a memory is still right after its files changed
  inktrace forget ID
  inktrace mcp    serve remember, recall and forget to agents, over stdin and stdout
  inktrace digest    print a short list of memories, for a session-start hook
  inktrace seed    print instructions for an agent to fill this project's memory
  inktrace export FILE    write the memories of all projects to a new JSON file
  inktrace import [--dry-run] FILE    merge an exported file; only import files you trust
  inktrace prune [--dry-run]    erase the superseded entries of all projects
  inktrace usage    summarize the sizes of recent digests and agent recalls
  inktrace project link [--merge] OLD_PATH
      give this moved folder the memories saved at its old path
  inktrace project forget [--yes] NAME
      erase a project and all its memories for good; without --yes only report them
  inktrace projects    list every project that has memories, with its path and count
  inktrace setup claude|codex    connect an agent: the MCP server and the digest hook
  inktrace setup --remove claude|codex    disconnect it; memories stay
  inktrace doctor    check the binary, database, project and agent connections
  inktrace version    print the version; --version does the same

--file names a file the memory is about, up to 5 times; recall and digest mark
the memory "may be stale" once one of them changes. recall --all-projects does
not show these marks.

Memories belong to the project of the current directory. Those saved with
--global show up in every project, and forget erases them for all. The database is
~/.local/share/inktrace/inktrace.db, or the file named by INKTRACE_DB.
`

// Exit codes.
const (
	exitOK    = 0
	exitError = 1
	exitUsage = 2
)

// seedHint follows the seed text when a person, not an agent, ran the command.
const seedHint = `
These are instructions for a coding agent; nothing has been saved.
Tell your agent: "Run ` + "`inktrace seed`" + ` and follow it"
`

// isTerminal reports whether w is a character device. That includes the null
// device, where an extra hint does no harm.
func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

// Run executes one command, for the project of the current directory, and
// returns the exit code.
func Run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return exitUsage
	}
	command, args := args[0], args[1:]
	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	var kind string
	var global, dryRun, merge, yes, allProjects, onlyStale, remove bool
	var supersedes, id int64
	var files []string
	var projectCommand string
	idFlag := func(target *int64) func(string) error {
		return func(s string) (err error) {
			*target, err = parseID(s)
			return err
		}
	}
	switch command {
	case "remember":
		flags.StringVar(&kind, "kind", "", "")
		flags.BoolVar(&global, "global", false, "")
		flags.Func("supersedes", "", idFlag(&supersedes))
		flags.Func("file", "", func(s string) error {
			files = append(files, s)
			return nil
		})
	case "recall":
		flags.Func("id", "", idFlag(&id))
		flags.BoolVar(&allProjects, "all-projects", false, "")
	case "list":
		flags.StringVar(&kind, "kind", "", "")
		flags.BoolVar(&onlyStale, "stale", false, "")
	case "prune", "import":
		flags.BoolVar(&dryRun, "dry-run", false, "")
	case "project":
		if len(args) != 0 {
			projectCommand, args = args[0], args[1:]
		}
		switch projectCommand {
		case "link":
			flags.BoolVar(&merge, "merge", false, "")
		case "forget":
			flags.BoolVar(&yes, "yes", false, "")
		default:
			fmt.Fprintf(stderr, "inktrace: the project commands are link and forget\n\n%s", usage)
			return exitUsage
		}
	case "setup":
		flags.BoolVar(&remove, "remove", false, "")
	case "confirm", "forget", "export", "mcp", "digest", "seed", "usage", "projects", "doctor", "version", "--version":
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usage)
		return exitOK
	default:
		fmt.Fprintf(stderr, "inktrace: unknown command %q\n\n%s", command, usage)
		return exitUsage
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Fprint(stdout, usage)
			return exitOK
		}
		fmt.Fprintf(stderr, "inktrace: %v\n\n%s", err, usage)
		return exitUsage
	}
	switch {
	case command == "mcp" || command == "digest" || command == "list" || command == "prune" || command == "usage" || command == "seed" ||
		command == "projects" || command == "doctor" || command == "version" || command == "--version":
		if flags.NArg() != 0 {
			fmt.Fprintf(stderr, "inktrace: %s takes no arguments\n\n%s", command, usage)
			return exitUsage
		}
	case command == "project":
		if flags.NArg() != 1 {
			what := "old path"
			if projectCommand == "forget" {
				what = "name"
			}
			fmt.Fprintf(stderr, "inktrace: project %s takes one %s, after any flags\n\n%s", projectCommand, what, usage)
			return exitUsage
		}
	case command == "setup":
		if flags.NArg() != 1 {
			fmt.Fprintf(stderr, "inktrace: setup takes one agent, claude or codex, after any flags\n\n%s", usage)
			return exitUsage
		}
	case command == "export" || command == "import":
		if flags.NArg() != 1 {
			fmt.Fprintf(stderr, "inktrace: %s takes one file, after any flags\n\n%s", command, usage)
			return exitUsage
		}
	case command == "confirm" || command == "forget":
		if flags.NArg() != 1 {
			fmt.Fprintf(stderr, "inktrace: %s takes one id\n\n%s", command, usage)
			return exitUsage
		}
		var err error
		if id, err = parseID(flags.Arg(0)); err != nil {
			fmt.Fprintf(stderr, "inktrace: %v\n\n%s", err, usage)
			return exitUsage
		}
	case command == "recall" && id != 0:
		if flags.NArg() != 0 {
			fmt.Fprintf(stderr, "inktrace: recall takes words or --id, not both\n\n%s", usage)
			return exitUsage
		}
	case flags.NArg() == 0 || command == "remember" && flags.NArg() > 1:
		fmt.Fprintf(stderr, "inktrace: %s takes one quoted text, after any flags\n\n%s", command, usage)
		return exitUsage
	}

	var err error
	switch {
	case command == "version" || command == "--version":
		fmt.Fprintf(stdout, "inktrace %s\n", version.String())
	case command == "seed":
		// Seed only prints text, so it works where the database cannot be written.
		fmt.Fprint(stdout, memory.SeedText)
		if isTerminal(stdout) {
			fmt.Fprint(stderr, seedHint)
		}
	case command == "prune":
		// Pruning covers every project, so it does not look for the current one.
		err = prune(ctx, dryRun, stdout)
	case command == "export":
		// Export and import cover every project too.
		err = exportFile(ctx, flags.Arg(0), stdout, stderr)
	case command == "import":
		err = importFile(ctx, flags.Arg(0), dryRun, stdout, stderr)
	case command == "usage":
		err = usageReport(ctx, stdout, stderr)
	case command == "projects":
		err = listProjects(ctx, stdout, stderr)
	case command == "project" && projectCommand == "forget":
		err = forgetProject(ctx, flags.Arg(0), yes, stdout, stderr)
	case command == "project":
		err = link(ctx, flags.Arg(0), merge, stdout)
	case command == "setup":
		// Setup touches no memories, so it opens no database.
		if remove {
			err = removeAgent(ctx, flags.Arg(0), stdout)
		} else {
			err = setupAgent(ctx, flags.Arg(0), stdout)
		}
	case command == "doctor":
		err = doctor(ctx, stdout)
	case command == "recall" && allProjects:
		err = recallAll(ctx, strings.Join(flags.Args(), " "), id, stdout, stderr)
	default:
		err = run(ctx, command, kind, strings.Join(flags.Args(), " "), global, supersedes, id, files, onlyStale, stdout, stderr)
	}
	if errors.Is(err, errSkipped) || errors.Is(err, errProblems) || errors.Is(err, errNotConfirmed) {
		// importFile, doctor and forgetProject already said what is wrong.
		return exitError
	}
	if errors.Is(err, setup.ErrUnknownAgent) {
		fmt.Fprintf(stderr, "inktrace: %v\n\n%s", err, usage)
		return exitUsage
	}
	if err != nil {
		fmt.Fprintf(stderr, "inktrace: %v\n", err)
		return exitError
	}
	return exitOK
}

func setupAgent(ctx context.Context, agent string, stdout io.Writer) error {
	result, err := setup.Run(ctx, agent)
	if err != nil {
		return err
	}
	server, hook := "already there", "already there in"
	if result.Registered {
		server = "added"
	}
	if result.HookAdded {
		hook = "added to"
	}
	fmt.Fprintf(stdout, "MCP server: %s\nsession-start hook: %s %s\n", server, hook, result.HookFile)
	if agent == "codex" {
		fmt.Fprint(stdout, codexNotes)
	}
	return nil
}

func removeAgent(ctx context.Context, agent string, stdout io.Writer) error {
	result, err := setup.Remove(ctx, agent)
	if err != nil {
		return err
	}
	server, hook := "not there", "not in"
	if result.Unregistered {
		server = "removed"
	}
	if result.HookRemoved {
		hook = "removed from"
	}
	fmt.Fprintf(stdout, "MCP server: %s\nsession-start hook: %s %s\n", server, hook, result.HookFile)
	return nil
}

const codexNotes = `
Codex skips a new or changed hook until you trust it: run /hooks in Codex.
For codex exec, you may need default_tools_approval_mode = "approve" under
[mcp_servers.inktrace] in Codex's config. It lets Codex call every tool, forget
included, without asking. Setup does not set it.
`

// errProblems means that doctor reported at least one problem.
var errProblems = errors.New("problems found")

// doctor prints one line per check. It runs every check, so one run shows
// everything that is wrong, and repairs nothing.
func doctor(ctx context.Context, stdout io.Writer) error {
	dir, err := os.Getwd()
	if err != nil {
		return err
	}
	var report strings.Builder
	problems := false
	line := func(level, format string, args ...any) {
		problems = problems || level == "problem"
		// An error may span lines, for example with a program's output.
		text := strings.ReplaceAll(strings.TrimSpace(fmt.Sprintf(format, args...)), "\n", "; ")
		fmt.Fprintf(&report, "%-9s%s\n", level, text)
	}

	path, found, err := setup.Binary(ctx)
	switch {
	case err != nil:
		line("problem", "inktrace: %v; agents run the one on PATH, so install it there", err)
	case found != version.String():
		line("note", "inktrace: %s is %s, but this one is %s; install the version you want agents to run",
			path, found, version.String())
	default:
		line("ok", "inktrace: %s (%s)", path, found)
	}

	status := workspace.Check(ctx, dir)
	if status.DatabaseErr != nil {
		line("problem", "database: %v; fix that file or set INKTRACE_DB to another", status.DatabaseErr)
	} else {
		line("ok", "database: %s", status.Database)
	}
	switch {
	case status.ProjectErr != nil:
		line("problem", "project: %s: %v; fix that and run doctor again", status.Project, status.ProjectErr)
	case status.DatabaseErr == nil && !status.Known:
		line("ok", "project: %s, no memories yet", status.Project)
	default:
		line("ok", "project: %s", status.Project)
	}

	connected, failed := false, false
	for _, agent := range setup.Agents {
		s, err := setup.Check(ctx, agent)
		fix := "run `inktrace setup " + agent + "`"
		switch {
		case err != nil:
			failed = true
			line("problem", "%s: %v; fix that and run doctor again", agent, err)
		case s.Registered && s.Hooked:
			connected = true
			line("ok", "%s: MCP server and session-start hook", agent)
			if agent == "codex" {
				line("note", "codex: it skips a hook you have not trusted; run /hooks in Codex to check")
			}
		case s.Registered:
			failed = true
			line("problem", "%s: no session-start hook in %s; %s", agent, s.HookFile, fix)
		case s.Hooked:
			failed = true
			line("problem", "%s: no MCP server; %s", agent, fix)
		default:
			line("note", "%s: not connected; to use it, %s", agent, fix)
		}
	}
	if !connected && !failed {
		line("problem", "agents: none connected; run `inktrace setup claude` or `inktrace setup codex`")
	}

	if _, err := io.WriteString(stdout, report.String()); err != nil {
		return err
	}
	if problems {
		return errProblems
	}
	return nil
}

// parseID reads a memory id written as 12 or #12.
func parseID(s string) (int64, error) {
	id, err := strconv.ParseInt(strings.TrimPrefix(s, "#"), 10, 64)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("invalid id %q", s)
	}
	return id, nil
}

func prune(ctx context.Context, dryRun bool, stdout io.Writer) error {
	n, err := workspace.Prune(ctx, dryRun)
	if err != nil {
		return err
	}
	done := "pruned"
	if dryRun {
		done = "would prune"
	}
	_, err = fmt.Fprintf(stdout, "%s %d superseded entries\n", done, n)
	return err
}

func exportFile(ctx context.Context, path string, stdout, stderr io.Writer) error {
	n, err := workspace.Export(ctx, path)
	if err != nil {
		return err
	}
	if n == 0 {
		fmt.Fprintln(stderr, "no memories to export")
		return nil
	}
	_, err = fmt.Fprintf(stdout, "exported %d memories to %s\n", n, path)
	return err
}

// errSkipped means that an import saved everything but some projects.
var errSkipped = errors.New("projects skipped")

func importFile(ctx context.Context, path string, dryRun bool, stdout, stderr io.Writer) error {
	result, err := workspace.Import(ctx, path, dryRun)
	if err != nil {
		return err
	}
	done := "imported"
	if dryRun {
		done = "would import"
	}
	if _, err := fmt.Fprintf(stdout, "%s %d memories, %d already here, %d superseded\n",
		done, result.Added, result.Known, result.Superseded); err != nil {
		return err
	}
	for _, p := range result.Skipped {
		// The name comes from the file, so it is quoted.
		fmt.Fprintf(stderr, "inktrace: skipped project %q, %d memories: cannot tell which project it is\n",
			p.Name, p.Memories)
	}
	if len(result.Skipped) > 0 {
		return errSkipped
	}
	return nil
}

// usageReport covers every project, so like prune it does not look for the
// current one.
func usageReport(ctx context.Context, stdout, stderr io.Writer) error {
	report, err := workspace.Usage(ctx)
	if err != nil {
		return err
	}
	if report == "" {
		fmt.Fprintln(stderr, "no usage recorded")
		return nil
	}
	_, err = io.WriteString(stdout, report)
	return err
}

// listProjects covers every project, so it does not look for the current one.
func listProjects(ctx context.Context, stdout, stderr io.Writer) error {
	found, err := workspace.Projects(ctx)
	if err != nil {
		return err
	}
	return writeFound(found, stdout, stderr)
}

// errNotConfirmed means forgetProject only reported, for lack of --yes.
var errNotConfirmed = errors.New("not confirmed")

// forgetProject names its project, so it does not look for the current one.
func forgetProject(ctx context.Context, name string, yes bool, stdout, stderr io.Writer) error {
	forgotten, err := workspace.ForgetProject(ctx, name, !yes)
	if err != nil {
		return err
	}
	verb := "would erase"
	if yes {
		verb = "erased"
	}
	var report strings.Builder
	fmt.Fprintf(&report, "%s %d memories and %d superseded entries of:\n", verb, forgotten.Memories, forgotten.Superseded)
	for _, alias := range forgotten.Aliases {
		fmt.Fprintf(&report, "  %q\n", alias.Value)
	}
	if _, err := io.WriteString(stdout, report.String()); err != nil {
		return err
	}
	if !yes {
		fmt.Fprintln(stderr, "inktrace: nothing erased; add --yes to erase it")
		return errNotConfirmed
	}
	return nil
}

func link(ctx context.Context, oldPath string, merge bool, stdout io.Writer) error {
	dir, err := os.Getwd()
	if err != nil {
		return err
	}
	moved, err := workspace.LinkProject(ctx, dir, oldPath, merge)
	if err != nil {
		return err
	}
	report := "linked to the project of " + oldPath
	if moved > 0 {
		report += fmt.Sprintf(", moved %d memories", moved)
	}
	_, err = fmt.Fprintln(stdout, report)
	return err
}

func run(ctx context.Context, command, kind, text string, global bool, supersedes, id int64, files []string, onlyStale bool, stdout, stderr io.Writer) error {
	dir, err := os.Getwd()
	if err != nil {
		return err
	}
	// The server uses the process's own stdin and stdout, and opens the
	// database at each tool call.
	if command == "mcp" {
		return mcp.Serve(ctx, dir)
	}
	// Unlike the commands below, digest and list must not record the project.
	if command == "digest" {
		digest, err := workspace.Digest(ctx, dir)
		if err != nil {
			return err
		}
		_, err = io.WriteString(stdout, digest)
		return err
	}
	if command == "list" {
		found, err := workspace.List(ctx, dir, kind, onlyStale)
		if err != nil {
			return err
		}
		// "no memories found" would read as an empty project.
		if found == "" && onlyStale {
			fmt.Fprintln(stderr, "no stale memories found")
			return nil
		}
		return writeFound(found, stdout, stderr)
	}
	ws, err := workspace.Open(ctx, dir)
	if err != nil {
		return err
	}
	defer ws.Close()

	if command == "remember" {
		saved, err := ws.Remember(ctx, kind, text, global, supersedes, files)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(stdout, saved.Report(supersedes, "run the same command with --supersedes ID"))
		return err
	}
	if command == "confirm" {
		if err := ws.Confirm(ctx, id); err != nil {
			return err
		}
		_, err = fmt.Fprintf(stdout, "confirmed #%d\n", id)
		return err
	}
	if command == "forget" {
		if err := ws.Forget(ctx, id); err != nil {
			return err
		}
		_, err = fmt.Fprintf(stdout, "forgot #%d\n", id)
		return err
	}
	if id != 0 {
		entry, err := ws.RecallID(ctx, id)
		if err != nil {
			return err
		}
		_, err = io.WriteString(stdout, entry)
		return err
	}
	found, err := ws.Recall(ctx, text)
	if err != nil {
		return err
	}
	return writeFound(found, stdout, stderr)
}

// recallAll is recall across every project, so it does not look for the current
// one.
func recallAll(ctx context.Context, query string, id int64, stdout, stderr io.Writer) error {
	if id != 0 {
		entry, err := workspace.RecallAllID(ctx, id)
		if err != nil {
			return err
		}
		_, err = io.WriteString(stdout, entry)
		return err
	}
	found, err := workspace.RecallAll(ctx, query)
	if err != nil {
		return err
	}
	return writeFound(found, stdout, stderr)
}

// writeFound prints the result of a search or a list.
func writeFound(found string, stdout, stderr io.Writer) error {
	if found == "" {
		fmt.Fprintln(stderr, "no memories found")
		return nil
	}
	_, err := io.WriteString(stdout, found)
	return err
}
