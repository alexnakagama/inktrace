// Command inktrace is a local-first memory layer shared by AI coding agents.
package main

import (
	"context"
	"os"

	"github.com/alexnakagama/inktrace/internal/cli"
)

func main() {
	os.Exit(cli.Run(context.Background(), os.Args[1:], os.Stdout, os.Stderr))
}
