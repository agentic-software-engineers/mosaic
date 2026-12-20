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
	app := &cli.App{Out: out, Runner: runner, Getenv: os.Getenv}
	// Before anything else: Mosaic works in a cage of o3s and nowhere else. Outside of one every call ends
	// here, the help and the version too.
	if err := app.CheckCage(); err != nil {
		report(errOut, err)
		return cli.ExitCode(err)
	}
	home, err := cli.Home()
	if err != nil {
		report(errOut, err)
		return cli.ExitCode(err)
	}
	app.Store = store.Open(home)
	root := newRoot(app)
	root.SetArgs(args)
	err = root.ExecuteContext(ctx)
	if err != nil {
		report(errOut, err)
	}
	return cli.ExitCode(err)
}

// report prints every error in one line of its own. Where a program failed, the last lines it printed follow the
// error, set in: they say in the words of the program what the exit code does not.
func report(errOut io.Writer, err error) {
	for _, one := range apart(err) {
		_, _ = fmt.Fprintf(errOut, "✗ %s\n", one)
		exit, ok := errors.AsType[command.Exit](one)
		if !ok || exit.Said == "" {
			continue
		}
		for line := range strings.SplitSeq(exit.Said, "\n") {
			_, _ = fmt.Fprintf(errOut, "    %s\n", line)
		}
	}
}

// apart splits an error that joins several into these errors, also where joined errors are joined again. Any
// other error stays one.
func apart(err error) []error {
	joined, ok := err.(interface{ Unwrap() []error }) //nolint:errorlint // only an error that joins others is split
	if !ok {
		return []error{err}
	}
	var all []error
	for _, one := range joined.Unwrap() {
		all = append(all, apart(one)...)
	}
	return all
}
