// Package flow puts the steps of the other blocks into the order of a run and says what it does while it does it.
// A run that goes through takes away what it made. A run that fails leaves everything as it is, and the next run
// of the same issue goes on at the step that failed.
package flow

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/agentic-software-engineers/mosaic/internal/command"
	"github.com/agentic-software-engineers/mosaic/internal/fault"
	"github.com/agentic-software-engineers/mosaic/internal/store"
)

// closingTime is how long the stopping of the containers or the removal of the project folder gets, also when the
// run itself was stopped.
const closingTime = 2 * time.Minute

// progressFile is the file in a project folder that says which issue the folder belongs to and which steps are
// done for it.
const progressFile = "progress.json"

// ErrUnfinished is the error for a run of an issue while another issue of the project is not finished.
var ErrUnfinished = fault.Busy("another issue of this project is not finished")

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

// ErrKept is the error for the removal of an issue that is built.
var ErrKept = fault.Invalid("a built issue cannot be removed")

// ErrAgentTime is the error for an agent that did not end in its time.
var ErrAgentTime = fault.Failed("the agent did not end in its time")

// Flow is what a piece of work is done with.
type Flow struct {
	Store *store.Store
	// Runner runs the programs of the machine: git, docker and the program of the Git host.
	Runner command.Runner
	// Out takes what the developer reads while the work goes on.
	Out io.Writer
	// Now is the time of the work: the log is named after it, and the runs start and end by it.
	Now func() time.Time
	// Getenv reads a variable of the environment Mosaic runs in.
	Getenv func(string) string
	// AgentTime is how long the coding agent gets for one issue.
	AgentTime time.Duration
}

// step is one step of a run.
type step struct {
	name string
	do   func(context.Context) error
	// until names the step that makes this one unnecessary once it is done: a later run of the issue leaves this
	// step out. Most steps name themselves. A step that names none is taken by every run: it costs little, and
	// the steps behind it rely on it.
	until string
}

// once is a step that a later run of the issue leaves out when it is done.
func once(name string, do func(context.Context) error) step {
	return step{name: name, do: do, until: name}
}

// progress is what a run writes into the project folder about itself: the issue the folder belongs to and the
// steps that are done for it. A run that fails leaves the folder as it is, and the next run of the issue goes on
// behind the steps that are done.
type progress struct {
	Issue string   `json:"issue"`
	Done  []string `json:"done"`
	// file is where the progress is kept. It is not written while the folder does not exist.
	file string
}

// readProgress reads the progress a run left in a project folder. A folder that does not exist has none.
func readProgress(file, issueNumber string) (p progress, found bool, err error) {
	err = store.ReadJSON(file, &p)
	if errors.Is(err, fs.ErrNotExist) {
		return progress{Issue: issueNumber, file: file}, false, nil
	}
	p.file = file
	return p, err == nil, err
}

// done writes down that a step is done.
func (p *progress) done(name string) error {
	p.Done = append(p.Done, name)
	// The first step that is written down is the clone, which makes the folder. Before it there is nothing to
	// go on with, and nothing is written.
	if _, err := os.Stat(filepath.Dir(p.file)); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return store.WriteJSON(p.file, p)
}

// walk takes the steps one after the other and ends at the first that fails. The error names the step. A step
// that is done for the issue is left out, and a step that is done once is written down.
func (f Flow) walk(ctx context.Context, p *progress, steps ...step) error {
	for _, s := range steps {
		if s.until != "" && slices.Contains(p.Done, s.until) {
			continue
		}
		if err := f.say("%s", s.name); err != nil {
			return err
		}
		if err := s.do(ctx); err != nil {
			// A step that ends with its context says why in words.
			if ctx.Err() != nil {
				err = halted(ctx.Err())
			}
			return fmt.Errorf("%s: %w", s.name, err)
		}
		if s.until != s.name {
			continue
		}
		if err := p.done(s.name); err != nil {
			return err
		}
	}
	return nil
}

// halt is the error of a step that ended because Mosaic was stopped or the time of the step was up. It says so in
// words and stays the error of the context.
type halt struct {
	text  string
	cause error
}

func (h halt) Error() string {
	return h.text
}

func (h halt) Unwrap() error {
	return h.cause
}

// halted is the error of a context that ended, in words.
func halted(cause error) error {
	if errors.Is(cause, context.DeadlineExceeded) {
		return halt{text: "it did not end in its time", cause: cause}
	}
	return halt{text: "Mosaic was stopped", cause: cause}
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
