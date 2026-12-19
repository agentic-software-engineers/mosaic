package command

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"slices"
	"strings"
	"syscall"
	"time"
)

// patience is how long a stopped program gets to end by itself before it is killed.
const patience = 10 * time.Second

// System is the Runner that starts the programs of this machine.
type System struct{}

// Run starts the program and waits until it ends.
func (System) Run(ctx context.Context, c Command) error {
	cmd := exec.CommandContext(ctx, c.Name, c.Args...) //nolint:gosec // G204: Mosaic itself names the programs it starts
	cmd.Dir = c.Dir
	cmd.Stdin = c.In
	cmd.Stdout = c.Out
	cmd.Stderr = c.Err
	// Of two entries of one name the program gets the later one: Set wins over the environment.
	cmd.Env = append(without(os.Environ(), c.Unset), c.Set...)
	// A group of its own, so that stopping reaches everything the program started.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
	}
	cmd.WaitDelay = patience

	err := cmd.Run()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if exit, ok := errors.AsType[*exec.ExitError](err); ok {
		return Exit{Command: c.String(), Code: exit.ExitCode()}
	}
	return err
}

// without is the environment without the variables of the given names.
func without(environment, names []string) []string {
	var kept []string
	for _, entry := range environment {
		name, _, _ := strings.Cut(entry, "=")
		if !slices.Contains(names, name) {
			kept = append(kept, entry)
		}
	}
	return kept
}
