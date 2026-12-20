package flow

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"

	"github.com/agentic-software-engineers/mosaic/internal/command"
	"github.com/agentic-software-engineers/mosaic/internal/folder"
	"github.com/agentic-software-engineers/mosaic/internal/image"
	"github.com/agentic-software-engineers/mosaic/internal/issue"
	"github.com/agentic-software-engineers/mosaic/internal/project"
	"github.com/agentic-software-engineers/mosaic/internal/run"
)

// Remove gives an issue up: it takes away what a run of the issue left on the machine, the folder and the
// containers, and deletes the issue. The project is then free for its other issues. An issue that is built stays:
// it has its result. What lies at the Git host, a branch or a pull request, is not touched.
func (f Flow) Remove(ctx context.Context, projectName, issueNumber string) (err error) {
	p, err := project.Read(f.Store, projectName)
	if err != nil {
		return err
	}
	given, err := issue.Read(f.Store, p.Name, issueNumber)
	if err != nil {
		return err
	}
	if given.State == issue.StateBuilt {
		return fmt.Errorf("%w: %s has the pull request %s", ErrKept, given.Number, given.PullRequest)
	}
	stackImage, err := image.Name(p.Stack)
	if err != nil {
		return err
	}
	// No run of the project is going while the issue is removed.
	unlock, err := run.Lock(f.Store, p.Name)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, unlock()) }()
	workDir, err := project.WorkDir(f.Store, p.Name)
	if err != nil {
		return err
	}
	left, found, err := readProgress(filepath.Join(workDir, progressFile), given.Number)
	if err != nil {
		return err
	}
	// The folder is taken away only when it belongs to this issue: the one of another issue stays for its run.
	if found && left.Issue == given.Number {
		// The log is not kept, only the last lines of a program that fails.
		opened, err := folder.Open(f.Store, p, stackImage, command.Logged(f.Runner, io.Discard))
		if err != nil {
			return err
		}
		if err := f.walk(ctx, &progress{}, step{name: "Remove the project folder", do: opened.Remove}); err != nil {
			return err
		}
	}
	if err := issue.Remove(f.Store, p.Name, given.Number); err != nil {
		return err
	}
	return f.say("✓ Issue %s of %s is removed", given.Number, p.Name)
}
