package flow

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/agentic-software-engineers/mosaic/internal/agent"
	"github.com/agentic-software-engineers/mosaic/internal/command"
	"github.com/agentic-software-engineers/mosaic/internal/folder"
	"github.com/agentic-software-engineers/mosaic/internal/host"
	"github.com/agentic-software-engineers/mosaic/internal/image"
	"github.com/agentic-software-engineers/mosaic/internal/issue"
	"github.com/agentic-software-engineers/mosaic/internal/project"
	"github.com/agentic-software-engineers/mosaic/internal/run"
)

// job is what a run works on: an issue with what the developer wrote and handed in for it, and the agent that
// builds it.
type job struct {
	issue        issue.Issue
	description  string
	documents    []string
	documentsDir string
	// descriptionFile is the file of the description, which becomes the description of the pull request.
	descriptionFile string
	agent           agent.Agent
	// author is whom the commits of the agent are written for: the account of the sign-in at the Git host. That
	// account pushes the commits, so author and pusher are always the same.
	author host.Account
}

// Run builds one issue of a project, from the clone of the repo to the pull request: it opens the project on the
// machine, lets the coding agent work on the issue in a container, hands the commits of the agent in, and takes
// everything away again. A repo that cannot be reached, a stack that does not start or an agent that commits
// nothing fails the step that needs it, and what the failed program said is in the log of the run.
func (f Flow) Run(ctx context.Context, projectName, issueNumber string) (err error) {
	p, err := project.Read(f.Store, projectName)
	if err != nil {
		return err
	}
	built, err := issue.Read(f.Store, p.Name, issueNumber)
	if err != nil {
		return err
	}
	// The file of the issue may have been changed by hand or by an agent since it was entered.
	if err := built.Check(); err != nil {
		return err
	}
	// A run gives an issue its result once. What is to be changed about it is a further issue.
	if built.State == issue.StateBuilt {
		return fmt.Errorf("%w: %s has the pull request %s, and a change to it is a further issue", ErrBuilt, built.Number, built.PullRequest)
	}
	work := job{issue: built}
	if work.agent, err = agent.Of(p.Agent); err != nil {
		return err
	}
	if err := work.agent.CheckSignIn(f.Getenv); err != nil {
		return err
	}
	if work.description, err = issue.Description(f.Store, p.Name, built.Number); err != nil {
		return err
	}
	if work.documents, err = issue.Inputs(f.Store, p.Name, built.Number); err != nil {
		return err
	}
	if work.documentsDir, err = issue.InputDir(f.Store, p.Name, built.Number); err != nil {
		return err
	}
	if work.descriptionFile, err = issue.DescriptionFile(f.Store, p.Name, built.Number); err != nil {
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
	log, err := f.openLog(p.Name, built.Number+"-run")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, log.Close()) }()
	opened, err := folder.Open(f.Store, p, stackImage, command.Logged(f.Runner, log))
	if err != nil {
		return err
	}
	if err := f.say("Running issue %s of %s (%s)\n    log: %s", built.Number, p.Name, p.Stack, log.Name()); err != nil {
		return err
	}
	if err := f.settle(p.Name); err != nil {
		return err
	}
	// From here on the run is written down, and the issue says that it is being built. How the run ended is
	// written down whatever happens.
	record, err := run.Add(f.Store, p.Name, built.Number)
	if err != nil {
		return err
	}
	work.issue.State = issue.StateBuilding
	if err := issue.Save(f.Store, p.Name, work.issue); err != nil {
		return err
	}
	defer func() { err = errors.Join(err, f.conclude(p.Name, &work, record, err)) }()

	if err := f.walk(ctx, f.ready(opened, &work)...); err != nil {
		return err
	}
	// From here on there is a folder with containers. It is taken away whatever happens, with time of its own
	// when the work was stopped.
	err = f.walk(ctx, f.open(opened, &work)...)
	removal, cancel := context.WithTimeout(context.WithoutCancel(ctx), removalTime)
	defer cancel()
	if removed := f.walk(removal, step{"Remove the project folder", opened.Remove}); err == nil {
		err = removed
	}
	if err != nil {
		return err
	}
	return f.say("✓ Issue %s of %s is built: %s", built.Number, p.Name, work.issue.PullRequest)
}

// endedEarly is the reason of a run that Mosaic did not see the end of.
const endedEarly = "Mosaic ended before the run did"

// settle writes down the end of every run of the project that never ended, because Mosaic was stopped hard while
// it was going. Whoever holds the lock of the project knows that no run of it is going: an issue that still says
// building is left over. Its open runs become broken, and so does the issue, as after every run that did not go
// through.
func (f Flow) settle(projectName string) error {
	issues, err := issue.List(f.Store, projectName)
	if err != nil {
		return err
	}
	for _, left := range issues {
		if left.State != issue.StateBuilding {
			continue
		}
		runs, err := run.List(f.Store, projectName, left.Number)
		if err != nil {
			return err
		}
		for _, going := range runs {
			if !going.Ended.IsZero() {
				continue
			}
			going.Ended = time.Now().UTC().Truncate(time.Second)
			going.Result = run.ResultBroken
			going.Reason = endedEarly
			if err := run.Save(f.Store, projectName, left.Number, going); err != nil {
				return err
			}
		}
		left.State = issue.StateBroken
		if err := issue.Save(f.Store, projectName, left); err != nil {
			return err
		}
		if err := f.note("Issue %s was left building by a run that never ended: it is broken now.", left.Number); err != nil {
			return err
		}
	}
	return nil
}

// conclude writes down how a run ended, in the run and in its issue. A run that went through is done and leaves
// its issue built, with the pull request. Every other run is broken and leaves its issue broken, with the reason
// in one line.
func (f Flow) conclude(projectName string, work *job, record run.Run, failed error) error {
	record.Ended = time.Now().UTC().Truncate(time.Second)
	record.Result = run.ResultDone
	work.issue.State = issue.StateBuilt
	if failed != nil {
		record.Result = run.ResultBroken
		record.Reason = run.Reason(failed.Error())
		work.issue.State = issue.StateBroken
	}
	return errors.Join(
		run.Save(f.Store, projectName, work.issue.Number, record),
		issue.Save(f.Store, projectName, work.issue),
	)
}

// span says a time in words: in minutes where it is whole minutes, else the way Go writes it.
func span(d time.Duration) string {
	switch {
	case d == time.Minute:
		return "1 minute"
	case d > time.Minute && d%time.Minute == 0:
		return fmt.Sprintf("%d minutes", d/time.Minute)
	default:
		return d.String()
	}
}

// ready are the steps that make the machine ready for a project folder. They make no folder themselves. What a
// step finds out for the later ones, it keeps in the job.
func (f Flow) ready(opened folder.Folder, work *job) []step {
	return []step{
		{"Ask the Git host whom the sign-in belongs to", func(ctx context.Context) (err error) {
			if work.author, err = opened.Host.Account(ctx, opened.Runner, opened.Project.Repo); err != nil {
				return err
			}
			return f.note("The commits of the run are written for %s.", work.author.Name)
		}},
		{"Prepare the image of " + opened.Project.Stack, func(ctx context.Context) error {
			built, err := image.Ensure(ctx, opened.Runner, opened.Project.Stack)
			if err != nil || !built {
				return err
			}
			return f.note("The image was missing and is built now.")
		}},
		{"Remove what an earlier attempt left", opened.Remove},
	}
}

// open are the steps from the clone of a project to the pull request of one issue. The agent changes the code and
// commits; every step around it is a fixed command of Mosaic.
func (f Flow) open(opened folder.Folder, work *job) []step {
	built := work.issue
	steps := []step{
		{"Clone the repo", opened.Clone},
		{"Take the branch " + built.Branch, func(ctx context.Context) error {
			made, err := opened.Switch(ctx, built.Branch)
			if err != nil || !made {
				return err
			}
			return f.note("The repo has no such branch: it is new.")
		}},
		{"Start the services", func(ctx context.Context) error { return opened.Start(ctx, work.author, f.AgentTime+spare) }},
		{"Hand the code to the container", func(ctx context.Context) error { return opened.HandIn(ctx, built.Branch) }},
		{"Check the services", opened.Check},
	}
	if len(work.documents) > 0 {
		steps = append(steps, step{"Hand the documents of the issue to the container", func(ctx context.Context) error {
			return opened.HandInDocuments(ctx, work.documentsDir, work.documents)
		}})
	}
	return append(steps,
		step{"Let the agent work", func(ctx context.Context) error {
			// The agent gets its time and no more. A stop of the run itself stays a stop.
			timed, cancel := context.WithTimeout(ctx, f.AgentTime)
			defer cancel()
			err := opened.Work(timed, folder.Work{
				Command:       work.agent.Command(),
				Task:          agent.Task(built.Title, work.description, folder.Documents, work.documents),
				Trust:         f.Getenv(cageTrust),
				TrustVariable: work.agent.Trust(),
			})
			if errors.Is(timed.Err(), context.DeadlineExceeded) && ctx.Err() == nil {
				return fmt.Errorf("%w: it was stopped after %s", ErrAgentTime, span(f.AgentTime))
			}
			return err
		}},
		step{"Fetch the commits of the agent", func(ctx context.Context) error { return opened.FetchCommits(ctx, built.Branch) }},
		step{"Push the branch " + built.Branch, func(ctx context.Context) error { return opened.Push(ctx, built.Branch) }},
		step{"Open the pull request", func(ctx context.Context) (err error) {
			// An issue that was built before has its pull request: the push added the new commits to it.
			if work.issue.PullRequest != "" {
				return f.note("It is open already: %s", work.issue.PullRequest)
			}
			if work.issue.PullRequest, err = opened.OpenPullRequest(ctx, built.Branch, built.Title, work.descriptionFile); err != nil {
				return err
			}
			return f.note("%s", work.issue.PullRequest)
		}},
	)
}
