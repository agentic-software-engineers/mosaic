// Command mosaic builds the issues of projects, from the issue to the pull request.
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/agentic-software-engineers/mosaic/internal/cli"
	"github.com/agentic-software-engineers/mosaic/internal/command"
	"github.com/agentic-software-engineers/mosaic/internal/store"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, command.System{}))
}

// run carries out one call of the command line and hands back the exit code of the program: 0 when the command
// did its work, 1 when it failed. An error is printed to errOut. The runner starts the programs a command needs.
func run(args []string, out, errOut io.Writer, runner command.Runner) int {
	// Whatever a command prints may hold text from outside: a title, a file name.
	out, errOut = cli.Visible(out), cli.Visible(errOut)
	// A signal to stop ends the command in progress.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	home, err := cli.Home()
	if err != nil {
		_, _ = fmt.Fprintf(errOut, "✗ %s\n", err)
		return 1
	}
	root := newRoot(&cli.App{Out: out, Store: store.Open(home), Runner: runner})
	root.SetArgs(args)
	if err := root.ExecuteContext(ctx); err != nil {
		_, _ = fmt.Fprintf(errOut, "✗ %s\n", err)
		return 1
	}
	return 0
}
