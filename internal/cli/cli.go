// Package cli translates command line arguments into core calls.
package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/alexnakagama/inktrace/internal/memory"
	"github.com/alexnakagama/inktrace/internal/project"
	"github.com/alexnakagama/inktrace/internal/store"
)

const usage = `inktrace: shared memory for AI coding agents

Usage:
  inktrace remember [--kind decision|fact|preference|gotcha] [--supersedes ID] "text"
  inktrace recall "words"
  inktrace forget ID

Memories belong to the project of the current directory. The database is
~/.local/share/inktrace/inktrace.db, or the file named by INKTRACE_DB.
`

// Exit codes.
const (
	exitOK    = 0
	exitError = 1
	exitUsage = 2
)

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
	var supersedes int64
	switch command {
	case "remember":
		flags.StringVar(&kind, "kind", "", "")
		flags.Func("supersedes", "", func(s string) (err error) {
			supersedes, err = parseID(s)
			return err
		})
	case "recall", "forget":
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
	var forget int64
	switch {
	case command == "forget":
		if flags.NArg() != 1 {
			fmt.Fprintf(stderr, "inktrace: forget takes one id\n\n%s", usage)
			return exitUsage
		}
		var err error
		if forget, err = parseID(flags.Arg(0)); err != nil {
			fmt.Fprintf(stderr, "inktrace: %v\n\n%s", err, usage)
			return exitUsage
		}
	case flags.NArg() == 0 || command == "remember" && flags.NArg() > 1:
		fmt.Fprintf(stderr, "inktrace: %s takes one quoted text, after any flags\n\n%s", command, usage)
		return exitUsage
	}

	if err := run(ctx, command, kind, strings.Join(flags.Args(), " "), supersedes, forget, stdout, stderr); err != nil {
		fmt.Fprintf(stderr, "inktrace: %v\n", err)
		return exitError
	}
	return exitOK
}

// parseID reads a memory id written as 12 or #12.
func parseID(s string) (int64, error) {
	id, err := strconv.ParseInt(strings.TrimPrefix(s, "#"), 10, 64)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("invalid id %q", s)
	}
	return id, nil
}

func run(ctx context.Context, command, kind, text string, supersedes, forget int64, stdout, stderr io.Writer) error {
	dir, err := os.Getwd()
	if err != nil {
		return err
	}
	aliases, err := project.Detect(ctx, dir)
	if err != nil {
		return err
	}
	path, err := databasePath()
	if err != nil {
		return err
	}
	db, err := store.Open(ctx, path)
	if err != nil {
		return err
	}
	defer db.Close()
	id, err := db.ResolveProject(ctx, aliases)
	if err != nil {
		return err
	}
	service := memory.NewService(db)

	if command == "remember" {
		saved, err := service.Remember(ctx, memory.Memory{ProjectID: id, Kind: kind, Content: text}, supersedes)
		if err != nil {
			return err
		}
		return printSaved(stdout, saved, supersedes)
	}
	if command == "forget" {
		if err := service.Forget(ctx, id, forget); err != nil {
			return err
		}
		_, err = fmt.Fprintf(stdout, "forgot #%d\n", forget)
		return err
	}
	found, err := service.Recall(ctx, id, text)
	if err != nil {
		return err
	}
	if found == "" {
		fmt.Fprintln(stderr, "no memories found")
		return nil
	}
	_, err = io.WriteString(stdout, found)
	return err
}

func printSaved(w io.Writer, saved memory.Saved, supersedes int64) error {
	line := fmt.Sprintf("saved #%d", saved.ID)
	if saved.Duplicate {
		line = fmt.Sprintf("already saved as #%d", saved.ID)
	}
	if supersedes != 0 && supersedes != saved.ID {
		line += fmt.Sprintf(", superseding #%d", supersedes)
	}
	if saved.Similar != "" {
		line += "\nsimilar entries (to replace one, run the same command with --supersedes ID):\n" +
			strings.TrimSuffix(saved.Similar, "\n")
	}
	_, err := fmt.Fprintln(w, line)
	return err
}

func databasePath() (string, error) {
	if path := os.Getenv("INKTRACE_DB"); path != "" {
		return path, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("find the database; set INKTRACE_DB: %w", err)
	}
	return filepath.Join(home, ".local", "share", "inktrace", "inktrace.db"), nil
}
