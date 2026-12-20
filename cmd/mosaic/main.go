// Command mosaic builds the issues of projects, from the issue to the pull request.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/agentic-software-engineers/mosaic/internal/cli"
	"github.com/agentic-software-engineers/mosaic/internal/command"
	"github.com/agentic-software-engineers/mosaic/internal/store"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, command.System{}))
}

// run carries out one call of the command line and hands back the exit code of the program: 0 when the command
// did its work, else the code of the kind of its error. An error is printed to errOut. The runner starts the
// programs a command needs.
func run(args []string, out, errOut io.Writer, runner command.Runner) int {
	// Whatever a command prints may hold text from outside: a title, a file name.
	out, errOut = cli.Visible(out), cli.Visible(errOut)
	// A signal to stop ends the command in progress.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	home, err := cli.Home()
	if err != nil {
		report(errOut, err)
		return cli.ExitCode(err)
	}
	root := newRoot(&cli.App{Out: out, Store: store.Open(home), Runner: runner, Getenv: os.Getenv})
	root.SetArgs(args)
	err = root.ExecuteContext(ctx)
	if err != nil {
		report(errOut, err)
	}
	return cli.ExitCode(err)
}

// report prints an error in one line. Where a program failed, the last lines it printed follow, set in: they say
// in the words of the program what the exit code does not.
func report(errOut io.Writer, err error) {
	_, _ = fmt.Fprintf(errOut, "✗ %s\n", err)
	exit, ok := errors.AsType[command.Exit](err)
	if !ok || exit.Said == "" {
		return
	}
	for line := range strings.SplitSeq(exit.Said, "\n") {
		_, _ = fmt.Fprintf(errOut, "    %s\n", line)
	}
}
