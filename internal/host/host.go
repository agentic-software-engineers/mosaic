// Package host is the Git host a project lies at. Every kind of host has a program of its own that holds the
// sign-in: Git gets its token from there.
package host

import (
	"fmt"
	"strings"

	"github.com/agentic-software-engineers/mosaic/internal/command"
	"github.com/agentic-software-engineers/mosaic/internal/fault"
)

// ErrNoHost is the error for a kind of Git host Mosaic has no way to.
var ErrNoHost = fault.Invalid("no such kind of Git host")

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
