// Package flow puts the steps of the other blocks into the order of one piece of work, says what it does while it
// does it, and takes away what it made when a step fails.
package flow

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/agentic-software-engineers/mosaic/internal/command"
	"github.com/agentic-software-engineers/mosaic/internal/fault"
	"github.com/agentic-software-engineers/mosaic/internal/store"
)

// removalTime is how long the removal of a project folder gets when the work itself was stopped.
const removalTime = 2 * time.Minute

// AgentTime is how long the coding agent gets for one issue.
const AgentTime = 60 * time.Minute

// spare is how much longer than the agent's time its container lives. The container ends by itself then, with
// everything that runs in it: that is the net below, for a program that is gone before the agent's time is up.
const spare = 30 * time.Minute

// cageTrust names the variable in which a cage of o3s names its file of certificates. The proxy of the cage reads
// the encrypted connections, so the agent in the container needs the same file to reach its model.
const cageTrust = "NODE_EXTRA_CA_CERTS"

// ErrBuilt is the error for a run of an issue that has its result already.
var ErrBuilt = fault.Exists("the issue is built already")

// ErrAgentTime is the error for an agent that did not end in its time.
var ErrAgentTime = fault.Unavailable("the agent did not end in its time")

// Flow is what a piece of work is done with.
type Flow struct {
	Store *store.Store
	// Runner runs the programs of the machine: git, docker and the program of the Git host.
	Runner command.Runner
	// Out takes what the developer reads while the work goes on.
	Out io.Writer
	// Now is the time the log of a piece of work is named after.
	Now func() time.Time
	// Getenv reads a variable of the environment Mosaic runs in.
	Getenv func(string) string
	// AgentTime is how long the coding agent gets for one issue.
	AgentTime time.Duration
}

// step is one step of a piece of work.
type step struct {
	name string
	do   func(context.Context) error
}

// walk takes the steps one after the other and ends at the first that fails. The error names the step.
func (f Flow) walk(ctx context.Context, steps ...step) error {
	for _, s := range steps {
		if err := f.say("%s", s.name); err != nil {
			return err
		}
		if err := s.do(ctx); err != nil {
			return fmt.Errorf("%s: %w", s.name, err)
		}
	}
	return nil
}

// note writes a line that belongs to the step above it, set in.
func (f Flow) note(format string, values ...any) error {
	return f.say("    "+format, values...)
}

// say writes one line for the developer.
func (f Flow) say(format string, values ...any) error {
	_, err := fmt.Fprintf(f.Out, format+"\n", values...)
	return err
}

// openLog makes the log of one piece of work: logs/<time>-<project>-<work>.log in the store, the time in UTC.
func (f Flow) openLog(projectName, work string) (*os.File, error) {
	name := fmt.Sprintf("%s-%s-%s.log", f.Now().UTC().Format("20060102-150405"), projectName, work)
	path := f.Store.Path("logs", name)
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return nil, err
	}
	return os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
}
