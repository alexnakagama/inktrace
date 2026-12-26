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
	"strings"

	"github.com/alexnakagama/inktrace/internal/memory"
	"github.com/alexnakagama/inktrace/internal/project"
	"github.com/alexnakagama/inktrace/internal/store"
)

const usage = `inktrace: shared memory for AI coding agents

Usage:
  inktrace remember [--kind decision|fact|preference|gotcha] "text"
  inktrace recall "words"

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
	switch command {
	case "remember":
		flags.StringVar(&kind, "kind", "", "")
	case "recall":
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
	if flags.NArg() == 0 || command == "remember" && flags.NArg() > 1 {
		fmt.Fprintf(stderr, "inktrace: %s takes one quoted text, after any flags\n\n%s", command, usage)
		return exitUsage
	}

	if err := run(ctx, command, kind, strings.Join(flags.Args(), " "), stdout, stderr); err != nil {
		fmt.Fprintf(stderr, "inktrace: %v\n", err)
		return exitError
	}
	return exitOK
}

func run(ctx context.Context, command, kind, text string, stdout, stderr io.Writer) error {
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
		saved, err := service.Remember(ctx, memory.Memory{ProjectID: id, Kind: kind, Content: text})
		if err != nil {
			return err
		}
		_, err = fmt.Fprintf(stdout, "saved #%d\n", saved)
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
