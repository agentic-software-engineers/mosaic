package flow

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/agentic-software-engineers/mosaic/internal/command"
	"github.com/agentic-software-engineers/mosaic/internal/folder"
	"github.com/agentic-software-engineers/mosaic/internal/image"
	"github.com/agentic-software-engineers/mosaic/internal/project"
	"github.com/agentic-software-engineers/mosaic/internal/run"
)

// Add takes a project into Mosaic. It opens the project once from the clone to the running services, so that a
// repo it cannot reach, a missing right or a stack that does not start shows now and not in the first run. The
// project is saved only when all of it went well, and nothing of the opening stays on the machine.
func (f Flow) Add(ctx context.Context, p project.Project) (err error) {
	if err := p.Check(); err != nil {
		return err
	}
	if _, err := project.Read(f.Store, p.Name); err == nil {
		return fmt.Errorf("%w: %s", project.ErrExists, p.Name)
	} else if !errors.Is(err, project.ErrNoProject) {
		return err
	}
	stackImage, err := image.Name(p.Stack)
	if err != nil {
		return err
	}
	unlock, err := run.Lock(f.Store, p.Name)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, unlock()) }()
	log, err := f.openLog(p.Name, "add")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, log.Close()) }()
	opened, err := folder.Open(f.Store, p, stackImage, command.Logged(f.Runner, log))
	if err != nil {
		return err
	}

	if err := f.say("Adding %s (%s)\n    log: %s", p.Name, describe(p), log.Name()); err != nil {
		return err
	}
	if err := f.walk(ctx, f.ready(opened)...); err != nil {
		return err
	}
	// From here on there is a folder with containers. It is taken away whatever happens, with time of its own
	// when the work was stopped.
	err = f.walk(ctx, f.open(opened)...)
	removal, cancel := context.WithTimeout(context.WithoutCancel(ctx), removalTime)
	defer cancel()
	if removed := f.walk(removal, step{"Remove the project folder", opened.Remove}); err == nil {
		err = removed
	}
	if err != nil {
		return err
	}
	if err := project.Add(f.Store, p); err != nil {
		return err
	}
	return f.say("✓ %s is added", p.Name)
}

// ready are the steps that make the machine ready for a project folder. They make no folder themselves.
func (f Flow) ready(opened folder.Folder) []step {
	return []step{
		{"Check Docker and the sign-in", func(ctx context.Context) error {
			if err := image.CheckDocker(ctx, opened.Runner); err != nil {
				return err
			}
			return opened.CheckSignIn(ctx)
		}},
		{"Prepare the image of " + opened.Project.Stack, func(ctx context.Context) error {
			_, built, err := image.Ensure(ctx, opened.Runner, opened.Project.Stack)
			if err != nil || !built {
				return err
			}
			return f.say("    The image was missing and is built now.")
		}},
		{"Remove what an earlier attempt left", opened.Remove},
	}
}

// open are the steps from the clone of a project to its running services.
func (f Flow) open(opened folder.Folder) []step {
	// empty is what the clone found out, for the step behind it.
	empty := false
	return []step{
		{"Clone the repo", func(ctx context.Context) error {
			if err := opened.Clone(ctx); err != nil {
				return err
			}
			has, err := opened.HasCommits(ctx)
			if err != nil || has {
				return err
			}
			empty = true
			return f.say("    The repo is empty.")
		}},
		{"Check the right to push", func(ctx context.Context) error {
			if empty {
				return f.say("    Left out: an empty repo holds nothing to try a push with.")
			}
			return opened.CheckPush(ctx)
		}},
		{"Lay the files of the stack", opened.Lay},
		{"Start the services", opened.Start},
		{"Check the services", opened.Check},
	}
}

// describe says in a few words what a project is made of: its stack and its options, in the order of their names.
func describe(p project.Project) string {
	parts := []string{p.Stack}
	for _, name := range slices.Sorted(maps.Keys(p.Options)) {
		parts = append(parts, name+" "+p.Options[name])
	}
	return strings.Join(parts, ", ")
}
