// Package host is the Git host a project lies at. Every kind of host answers the same questions with its own
// program: whether it is signed in to the server of a repo, and where Git gets its token from.
package host

import (
	"context"
	"fmt"
	"strings"

	"github.com/agentic-software-engineers/mosaic/internal/command"
	"github.com/agentic-software-engineers/mosaic/internal/fault"
)

// ErrNoHost is the error for a kind of Git host Mosaic has no way to.
var ErrNoHost = fault.Invalid("no such kind of Git host")

// ErrSignIn is the error for a host whose program has no sign-in for the server of the repo.
var ErrSignIn = fault.Unavailable("the program of the Git host is not signed in to the host of the repo")

// Host is one kind of Git host. Of finds it by its name: a Host made any other way answers nothing.
type Host struct {
	// Name is the kind as a project names it.
	Name string
	// program is the command line program of the host. It holds the sign-in.
	program string
}

// hosts are the kinds of Git host Mosaic has a way to, in the order of their names.
var hosts = []Host{
	{Name: "github", program: "gh"},
}

// Names lists the kinds of Git host a project can name.
func Names() []string {
	names := make([]string, len(hosts))
	for i, h := range hosts {
		names[i] = h.Name
	}
	return names
}

// Of finds the kind of Git host of the given name.
func Of(name string) (Host, error) {
	for _, h := range hosts {
		if h.Name == name {
			return h, nil
		}
	}
	return Host{}, fmt.Errorf("%w (the kinds are %s)", ErrNoHost, strings.Join(Names(), ", "))
}

// CheckSignIn asks the program of the host whether it is signed in to the server the repo lies on. Git gets its
// token from there.
func (h Host) CheckSignIn(ctx context.Context, r command.Runner, server string) error {
	if h.program == "" {
		return ErrNoHost
	}
	status, err := command.Command{Name: h.program, Args: []string{"auth", "status", "--hostname"}}.WithValues(server)
	if err != nil {
		return err
	}
	if err := r.Run(ctx, status); err != nil {
		// A stop of Mosaic is no answer of the program.
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("%w: sign in with %s auth login: %w", ErrSignIn, h.program, err)
	}
	return nil
}

// Git is a command of Git that talks to the host. Git asks the program of the host for the token, for this one
// command only: nothing is written into the Git settings of the user.
func (h Host) Git(dir string, args ...string) command.Command {
	// The empty helper drops every helper the user has set, so only the program of the host answers.
	token := []string{"-c", "credential.helper=", "-c", "credential.helper=!" + h.program + " auth git-credential"}
	return command.Command{
		Dir:  dir,
		Name: "git",
		Args: append(token, args...),
		// Without a sign-in Git fails, it never asks in the terminal.
		Set: []string{"GIT_TERMINAL_PROMPT=0"},
	}
}
