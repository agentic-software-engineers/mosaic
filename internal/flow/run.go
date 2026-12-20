package flow

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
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
// nothing fails the step that needs it, and what the failed program said is in the log of the run. Then nothing
// is taken away: the folder and the stopped containers stay, a new run of the issue goes on at the step that
// failed, and no other issue of the project is run before this one is built. An issue is built once its pull
// request is open: when the removal after it fails, the next run of the project takes the folder away first.
func (f Flow) Run(ctx context.Context, projectName, issueNumber string) (err error) {
	p, work, stackImage, err := f.prepare(projectName, issueNumber)
	if err != nil {
		return err
	}
	given := work.issue
	unlock, err := run.Lock(f.Store, p.Name)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, unlock()) }()
	left, resumed, leftBy, err := f.claim(p.Name, given.Number)
	if err != nil {
		return err
	}
	log, err := f.openLog(p.Name, given.Number+"-run")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, log.Close()) }()
	opened, err := folder.Open(f.Store, p, stackImage, command.Logged(f.Runner, log))
	if err != nil {
		return err
	}
	if err := f.say("Running issue %s of %s (%s)\n    log: %s", given.Number, p.Name, p.Stack, log.Name()); err != nil {
		return err
	}
	if resumed {
		if err := f.note("Going on where the last run of this issue stopped."); err != nil {
			return err
		}
	}
	if leftBy != "" {
		if err := f.walk(ctx, &left, step{name: "Remove what issue " + leftBy + " left", do: opened.Remove}); err != nil {
			return err
		}
	}
	if err := f.settle(p.Name); err != nil {
		return err
	}
	// From here on the run is written down, and the issue says that it is being built. How the run ended is
	// written down whatever happens.
	record, err := run.Add(f.Store, p.Name, given.Number, f.Now())
	if err != nil {
		return err
	}
	work.issue.State = issue.StateBuilding
	if err := issue.Save(f.Store, p.Name, work.issue); err != nil {
		return err
	}
	defer func() { err = errors.Join(err, f.conclude(p.Name, &work, record, err)) }()

	err = f.walk(ctx, &left, f.steps(opened, &work)...)
	// What comes now gets time of its own, also when the run was stopped.
	closing, cancel := context.WithTimeout(context.WithoutCancel(ctx), closingTime)
	defer cancel()
	if err != nil {
		// A run that fails leaves everything as it is, so that the next run of the issue goes on at the step
		// that failed. Only the containers are stopped: nothing works on in them unseen.
		if _, missing := os.Stat(opened.Path); missing != nil {
			return err
		}
		return errors.Join(err, f.walk(closing, &left, step{name: "Stop the services", do: opened.Stop}))
	}
	if err := f.walk(closing, &left, step{name: "Remove the project folder", do: opened.Remove}); err != nil {
		return err
	}
	return f.say("✓ Issue %s of %s is built: %s", given.Number, p.Name, work.issue.PullRequest)
}

// prepare reads and checks everything a run of an issue needs before it touches anything: the project, the issue
// with its description and its documents, the agent with its sign-in, and the name of the image of the stack.
func (f Flow) prepare(projectName, issueNumber string) (p project.Project, work job, stackImage string, err error) {
	if p, err = project.Read(f.Store, projectName); err != nil {
		return p, work, "", err
	}
	if work.issue, err = issue.Read(f.Store, p.Name, issueNumber); err != nil {
		return p, work, "", err
	}
	given := work.issue
	// The file of the issue may have been changed by hand or by an agent since it was entered.
	if err := given.Check(); err != nil {
		return p, work, "", err
	}
	// A run gives an issue its result once. What is to be changed about it is a further issue.
	if given.State == issue.StateBuilt {
		return p, work, "", fmt.Errorf("%w: %s has the pull request %s, and a change to it is a further issue", ErrBuilt, given.Number, given.PullRequest)
	}
	if work.agent, err = agent.Of(p.Agent); err != nil {
		return p, work, "", err
	}
	if err := work.agent.CheckSignIn(f.Getenv); err != nil {
		return p, work, "", err
	}
	if work.description, err = issue.Description(f.Store, p.Name, given.Number); err != nil {
		return p, work, "", err
	}
	if work.documents, err = issue.Inputs(f.Store, p.Name, given.Number); err != nil {
		return p, work, "", err
	}
	if work.documentsDir, err = issue.InputDir(f.Store, p.Name, given.Number); err != nil {
		return p, work, "", err
	}
	if work.descriptionFile, err = issue.DescriptionFile(f.Store, p.Name, given.Number); err != nil {
		return p, work, "", err
	}
	stackImage, err = image.Name(p.Stack)
	return p, work, stackImage, err
}

// claim looks at what the last run of the project left in its folder, for a run of the given issue. Only whoever
// holds the lock of the project may call it. It hands back the progress the run goes on from, whether that is the
// progress of an earlier run of this issue, and the issue whose folder is to be taken away first. A folder of
// another issue that is not built stays as it is: that issue is run to its end first.
func (f Flow) claim(projectName, issueNumber string) (left progress, resumed bool, leftBy string, err error) {
	workDir, err := project.WorkDir(f.Store, projectName)
	if err != nil {
		return left, false, "", err
	}
	left, resumed, err = readProgress(filepath.Join(workDir, progressFile), issueNumber)
	if err != nil || left.Issue == issueNumber {
		return left, resumed, "", err
	}
	other, err := issue.Read(f.Store, projectName, left.Issue)
	if err != nil {
		return left, false, "", err
	}
	if other.State != issue.StateBuilt {
		return left, false, "", fmt.Errorf("%w: %s", ErrUnfinished, left.Issue)
	}
	// The folder of a built issue is only waiting to be taken away: the run takes it away first.
	return progress{Issue: issueNumber, file: left.file}, false, left.Issue, nil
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
			going.Ended = f.Now().UTC().Truncate(time.Second)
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
// its issue built, with the pull request. Every other run is broken, with the reason in one line, and leaves its
// issue broken: an issue whose pull request is open stays built.
func (f Flow) conclude(projectName string, work *job, record run.Run, failed error) error {
	record.Ended = f.Now().UTC().Truncate(time.Second)
	record.Result = run.ResultDone
	work.issue.State = issue.StateBuilt
	if failed != nil {
		record.Result = run.ResultBroken
		record.Reason = run.Reason(failed.Error())
		if work.issue.PullRequest == "" {
			work.issue.State = issue.StateBroken
		}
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

// steps are the steps of a run, from the question for the account to the pull request. The agent changes the code
// and commits; every step around it is a fixed command of Mosaic. What a step finds out for the later ones, it
// keeps in the job.
func (f Flow) steps(opened folder.Folder, work *job) []step {
	given := work.issue
	fetch := "Fetch the commits of the agent"
	// The issue as the agent reads it: in its task, and in a file of the container.
	text := given.Text(work.description)
	return []step{
		{name: "Ask the Git host whom the sign-in belongs to", do: func(ctx context.Context) (err error) {
			if work.author, err = opened.Host.Account(ctx, opened.Runner, opened.Project.Repo); err != nil {
				return err
			}
			return f.note("The commits of the run are written for %s.", work.author.Name)
		}},
		{name: "Prepare the image of " + opened.Project.Stack, do: func(ctx context.Context) error {
			built, err := image.Ensure(ctx, opened.Runner, opened.Project.Stack)
			if err != nil || !built {
				return err
			}
			return f.note("The image was missing and is built now.")
		}},
		once("Clone the repo", opened.Clone),
		once("Take the branch "+given.Branch, func(ctx context.Context) error {
			made, err := opened.Switch(ctx, given.Branch)
			if err != nil || !made {
				return err
			}
			return f.note("The repo has no such branch: it is new.")
		}),
		// Starting is taken by every run: containers that were stopped start again, with what they hold.
		{name: "Start the services", do: func(ctx context.Context) error {
			return opened.Start(ctx, work.author, f.AgentTime+spare)
		}},
		once("Hand the code to the container", func(ctx context.Context) error { return opened.HandIn(ctx, given.Branch) }),
		{name: "Check the services", do: opened.Check},
		// Every run hands the issue in: the container holds it as the store does now.
		{name: "Hand the issue to the container", do: func(ctx context.Context) error {
			return opened.HandInIssue(ctx, text, work.documentsDir, work.documents)
		}},
		// The agent works again until its commits are fetched: a run that ends without them is not done.
		{name: "Let the agent work", until: fetch, do: func(ctx context.Context) error {
			// The agent gets its time and no more. A stop of the run itself stays a stop.
			timed, cancel := context.WithTimeout(ctx, f.AgentTime)
			defer cancel()
			err := opened.Work(timed, folder.Work{
				Command:       work.agent.Command(),
				Task:          agent.Task(text, folder.IssueFile, folder.Documents, work.documents),
				Trust:         f.Getenv(cageTrust),
				TrustVariable: work.agent.Trust(),
			})
			if errors.Is(timed.Err(), context.DeadlineExceeded) && ctx.Err() == nil {
				return fmt.Errorf("%w: it was stopped after %s", ErrAgentTime, span(f.AgentTime))
			}
			return err
		}},
		once(fetch, func(ctx context.Context) error { return opened.FetchCommits(ctx, given.Branch) }),
		once("Push the branch "+given.Branch, func(ctx context.Context) error { return opened.Push(ctx, given.Branch) }),
		once("Open the pull request", func(ctx context.Context) (err error) {
			// An issue that was built before has its pull request: the push added the new commits to it.
			if work.issue.PullRequest != "" {
				return f.note("It is open already: %s", work.issue.PullRequest)
			}
			if work.issue.PullRequest, err = opened.OpenPullRequest(ctx, given.Branch, given.Title, work.descriptionFile); err != nil {
				return err
			}
			// With its pull request the issue has its result, whatever comes after.
			work.issue.State = issue.StateBuilt
			if err := issue.Save(f.Store, opened.Project.Name, work.issue); err != nil {
				return err
			}
			return f.note("%s", work.issue.PullRequest)
		}),
	}
}
