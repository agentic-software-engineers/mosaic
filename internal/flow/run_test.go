package flow_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agentic-software-engineers/mosaic/internal/agent"
	"github.com/agentic-software-engineers/mosaic/internal/command"
	"github.com/agentic-software-engineers/mosaic/internal/commandtest"
	"github.com/agentic-software-engineers/mosaic/internal/flow"
	"github.com/agentic-software-engineers/mosaic/internal/folder"
	"github.com/agentic-software-engineers/mosaic/internal/image"
	"github.com/agentic-software-engineers/mosaic/internal/issue"
	"github.com/agentic-software-engineers/mosaic/internal/project"
	"github.com/agentic-software-engineers/mosaic/internal/run"
	"github.com/agentic-software-engineers/mosaic/internal/store"
	"github.com/agentic-software-engineers/mosaic/internal/storetest"
)

// bench is a Mosaic for the tests: a new store, a stand-in for the programs of the machine, and what Mosaic says.
type bench struct {
	flow    flow.Flow
	store   *store.Store
	root    string
	machine *commandtest.Fake
	out     *bytes.Buffer
	// The values the commands of the tests are made of.
	work, path, image, name string
}

// The starts of the commands a test answers in its own way.
const (
	account = "gh api"
	inspect = "docker image inspect"
	build   = "docker build"
	clone   = "git -c credential.helper= -c credential.helper=!gh auth git-credential clone"
	head    = "git rev-parse"
	known   = "git rev-parse --verify --quiet refs/remotes"
	down    = "docker compose --project-name"
)

// newBench is a bench that holds the project shop with the issue 001. Its machine has the image of the stack,
// clones into the work folder and finds a commit in the repo.
func newBench(t *testing.T) *bench {
	t.Helper()
	s := storetest.WithIssue(t)
	root := s.Path()
	machine := commandtest.Machine()
	out := &bytes.Buffer{}
	name, err := image.Name("plain")
	if err != nil {
		t.Fatalf("image.Name = %v", err)
	}
	opened, err := folder.Open(s, storetest.Shop(), name, machine)
	if err != nil {
		t.Fatalf("folder.Open = %v", err)
	}
	// Git makes the folder it clones into.
	machine.On(clone, func(_ context.Context, c command.Command) error {
		return os.MkdirAll(c.Args[len(c.Args)-1], 0o750)
	})
	return &bench{
		flow: flow.Flow{
			Store:     s,
			Runner:    machine,
			Out:       out,
			Now:       func() time.Time { return time.Date(2026, 12, 10, 8, 15, 30, 0, time.UTC) },
			Getenv:    commandtest.SignedIn,
			AgentTime: time.Minute,
		},
		store: s, root: root, machine: machine, out: out,
		work: filepath.Join(root, "work"), path: opened.Path, image: name, name: opened.Name,
	}
}

// compose is how every command of Docker Compose for the folder of the project starts.
func (b *bench) compose() string {
	return "docker compose --project-name " + b.name + " --env-file stack/.env --file stack/compose.yaml"
}

// commands are the commands of a run that goes well, with the image there and a repo that has a commit.
func (b *bench) commands() []string {
	compose := b.compose()
	return []string{
		"gh api --hostname example.com user --jq .id, .login, (.name // .login)",
		"docker image inspect --format {{.Id}} " + b.image,
		clone + " --quiet https://example.com/team/shop.git " + filepath.Join(b.path, "repo"),
		"git rev-parse --verify --quiet HEAD",
		"git rev-parse --verify --quiet refs/remotes/origin/feat/notes",
		"git switch --quiet feat/notes",
		compose + " up --detach --wait --wait-timeout 120",
		"git bundle create --quiet " + filepath.Join(b.path, "stack", "in.bundle") + " feat/notes",
		compose + ` exec --no-TTY app sh -c mkdir -p "$(dirname "$1")" && cat > "$1" sh /workspace/bundle/in.bundle`,
		compose + ` exec --no-TTY app sh -c find /workspace/build -mindepth 1 -delete && git clone --quiet --branch "$1" /workspace/bundle/in.bundle /workspace/build && rm /workspace/bundle/in.bundle sh feat/notes`,
		compose + " exec --no-TTY app mosaic check",
		compose + ` exec --no-TTY app sh -c mkdir -p "$(dirname "$1")" && cat > "$1" sh /workspace/issue/issue.md`,
		compose + " exec --no-TTY app claude --print --dangerously-skip-permissions --settings /etc/mosaic/claude/settings.json --output-format stream-json --verbose",
		"git rev-parse --verify HEAD",
		compose + " exec --no-TTY app git bundle create --quiet - " + commandtest.Commit + "..feat/notes",
		"git -c core.hooksPath=/dev/null pull --quiet --ff-only " + filepath.Join(b.path, "stack", "out.bundle") + " feat/notes",
		clone[:len(clone)-len("clone")] + "-c core.hooksPath=/dev/null push --quiet origin refs/heads/feat/notes:refs/heads/feat/notes",
		"gh pr create --repo example.com/team/shop --head feat/notes --title=Notes --body-file " + filepath.Join(b.root, "projects", "shop", "issues", "001", "issue.md"),
		b.remove(),
	}
}

// remove is the command that takes the containers of the project away, and stop the one that only stops them.
func (b *bench) remove() string {
	return "docker compose --project-name " + b.name + " down --volumes --remove-orphans"
}

func (b *bench) stop() string {
	return "docker compose --project-name " + b.name + " stop"
}

// gone reports whether the work folder of the project is gone.
func (b *bench) gone() bool {
	_, err := os.Stat(b.path)
	return os.IsNotExist(err)
}

func TestRunOpensTheProjectAndTakesItAway(t *testing.T) {
	b := newBench(t)

	err := b.flow.Run(t.Context(), "shop", "001")

	if err != nil {
		t.Fatalf("Run = %v", err)
	}
	if want := b.commands(); !reflect.DeepEqual(b.machine.Calls, want) {
		t.Errorf("the commands were\n%s\nwant\n%s", strings.Join(b.machine.Calls, "\n"), strings.Join(want, "\n"))
	}
	got, err := project.Read(b.store, "shop")
	if err != nil || !reflect.DeepEqual(got, storetest.Shop()) {
		t.Errorf("the store holds %+v, %v, want the project as it was: %+v", got, err, storetest.Shop())
	}
	if !b.gone() {
		t.Error("the work folder is still there after the run")
	}
}

func TestRunSaysWhatItDoesWhileItDoesIt(t *testing.T) {
	b := newBench(t)

	err := b.flow.Run(t.Context(), "shop", "001")

	want := "Running issue 001 of shop (plain)\n" +
		"    log: " + filepath.Join(b.root, "logs", "20261210-081530-shop-001-run.log") + "\n" +
		"Ask the Git host whom the sign-in belongs to\n" +
		"    The commits of the run are written for Shop Developer.\n" +
		"Prepare the image of plain\n" +
		"Clone the repo\n" +
		"Take the branch feat/notes\n" +
		"Start the services\n" +
		"Hand the code to the container\n" +
		"Check the services\n" +
		"Hand the issue to the container\n" +
		"Let the agent work\n" +
		"Fetch the commits of the agent\n" +
		"Push the branch feat/notes\n" +
		"Open the pull request\n" +
		"    https://example.com/team/shop/pull/7\n" +
		"Remove the project folder\n" +
		"✓ Issue 001 of shop is built: https://example.com/team/shop/pull/7\n"
	if err != nil || b.out.String() != want {
		t.Errorf("Run = %v and said\n%s\nwant\n%s", err, b.out.String(), want)
	}
}

func TestRunWritesEveryCommandIntoTheLogOfThisRun(t *testing.T) {
	b := newBench(t)
	b.machine.On(b.compose()+" exec", commandtest.Print("✓ The environment of plain is ready.\n"))

	if err := b.flow.Run(t.Context(), "shop", "001"); err != nil {
		t.Fatalf("Run = %v", err)
	}

	log, err := os.ReadFile(filepath.Join(b.root, "logs", "20261210-081530-shop-001-run.log"))
	if err != nil {
		t.Fatalf("the log gives %v", err)
	}
	for _, call := range b.machine.Calls {
		if !strings.Contains(string(log), "\n$ "+call+"\n") {
			t.Errorf("the log lacks the command %q", call)
		}
	}
	if !strings.Contains(string(log), "mosaic check\n✓ The environment of plain is ready.\n") {
		t.Errorf("the log lacks what mosaic check printed, it reads\n%s", log)
	}
}

func TestRunBuildsTheImageThatIsMissingAndSaysSo(t *testing.T) {
	b := newBench(t)
	b.machine.On(inspect, commandtest.Fail(1))

	err := b.flow.Run(t.Context(), "shop", "001")

	if err != nil {
		t.Fatalf("Run = %v", err)
	}
	if built := b.machine.Calls[2]; !strings.HasPrefix(built, "docker build --tag "+b.image+" ") {
		t.Errorf("the third command was %q, want the build of the image %s", built, b.image)
	}
	if said := "Prepare the image of plain\n    The image was missing and is built now.\n"; !strings.Contains(b.out.String(), said) {
		t.Errorf("Run said\n%s\nwant in it\n%s", b.out.String(), said)
	}
}

func TestRunEndsAtARepoThatIsEmpty(t *testing.T) {
	b := newBench(t)
	b.machine.On(head, commandtest.Fail(1))

	err := b.flow.Run(t.Context(), "shop", "001")

	if !errors.Is(err, folder.ErrEmpty) || !strings.HasPrefix(err.Error(), "Clone the repo: ") || len(b.machine.Calls) != 5 {
		t.Errorf("Run = %v after %d commands, want the empty repo named at the clone and nothing started", err, len(b.machine.Calls))
	}
}

func TestRunMakesTheBranchTheRepoDoesNotHaveAndSaysSo(t *testing.T) {
	b := newBench(t)
	b.machine.On(known, commandtest.Fail(1))

	err := b.flow.Run(t.Context(), "shop", "001")

	said := "Take the branch feat/notes\n    The repo has no such branch: it is new.\n"
	if err != nil || !strings.Contains(b.out.String(), said) || !slices.Contains(b.machine.Calls, "git switch --quiet --create feat/notes") {
		t.Errorf("Run = %v after the commands\n%s\nand said\n%s\nwant the branch made and said as new", err, strings.Join(b.machine.Calls, "\n"), b.out.String())
	}
}

func TestRunEndsAtTheStepThatFailsAndLeavesEverythingAsItIs(t *testing.T) {
	cases := []struct {
		name string
		// fails is the start of the command that fails, step is the step the error names.
		fails, step string
		// ran is how many commands of a good run ran before the run ended.
		ran int
	}{
		{"the clone", clone, "Clone the repo", 3},
		{"the look for a commit", head, "Clone the repo", 4},
		{"the look for the branch", known, "Take the branch feat/notes", 5},
		{"the switch to the branch", "git switch", "Take the branch feat/notes", 6},
		{"the start of the services", "COMPOSE up", "Start the services", 7},
		{"the packing of the code", "git bundle create", "Hand the code to the container", 8},
		{"the writing into the container", "COMPOSE exec --no-TTY app sh -c mkdir", "Hand the code to the container", 9},
		{"the clone in the container", "COMPOSE exec --no-TTY app sh -c find", "Hand the code to the container", 10},
		{"the check of the services", "COMPOSE exec --no-TTY app mosaic check", "Check the services", 11},
		{"the work of the agent", "COMPOSE exec --no-TTY app claude", "Let the agent work", 13},
		{"the question for the commit", "git rev-parse --verify HEAD", "Fetch the commits of the agent", 14},
		{"the packing of the commits", "COMPOSE exec --no-TTY app git bundle", "Fetch the commits of the agent", 15},
		{"the taking of the commits", "git -c core.hooksPath=/dev/null pull", "Fetch the commits of the agent", 16},
		{"the push", "git -c credential.helper= -c credential.helper=!gh auth git-credential -c core.hooksPath", "Push the branch feat/notes", 17},
		{"the pull request", "gh pr create", "Open the pull request", 18},
	}
	for _, c := range cases {
		b := newBench(t)
		b.machine.On(strings.Replace(c.fails, "COMPOSE", b.compose(), 1), commandtest.Fail(42))

		err := b.flow.Run(t.Context(), "shop", "001")

		if err == nil || !strings.HasPrefix(err.Error(), c.step+": ") || command.Code(err) != 42 {
			t.Errorf("%s: Run = %v, want the step %q named with the exit code 42", c.name, err, c.step)
		}
		// Only the containers are stopped: nothing is taken away.
		want := slices.Concat(b.commands()[:c.ran], []string{b.stop()})
		if !reflect.DeepEqual(b.machine.Calls, want) {
			t.Errorf("%s: the commands were\n%s\nwant\n%s", c.name, strings.Join(b.machine.Calls, "\n"), strings.Join(want, "\n"))
		}
		if b.gone() || !strings.HasSuffix(b.out.String(), "Stop the services\n") || strings.Contains(b.out.String(), "✓") {
			t.Errorf("%s: the folder gone %v, said\n%s\nwant the folder still there, the stop said last and no success said", c.name, b.gone(), b.out.String())
		}
	}
}

func TestRunStopsNothingWhenItEndsBeforeItMadeAFolder(t *testing.T) {
	b := newBench(t)
	b.machine.On(account, commandtest.Fail(4))

	err := b.flow.Run(t.Context(), "shop", "001")

	if command.Code(err) != 4 || len(b.machine.Calls) != 1 || !b.gone() {
		t.Errorf("Run = %v after the commands %q, the folder gone %v, want the exit code 4 of gh, no further command and no folder", err, b.machine.Calls, b.gone())
	}
}

func TestANewRunOfAnIssueGoesOnAtTheStepThatFailed(t *testing.T) {
	b := newBench(t)
	push := "git -c credential.helper= -c credential.helper=!gh auth git-credential -c core.hooksPath"
	b.machine.On(push, commandtest.Fail(1))
	if err := b.flow.Run(t.Context(), "shop", "001"); err == nil {
		t.Fatal("Run = no error, want the push to fail")
	}
	first := len(b.machine.Calls)
	b.machine.On(push, nil)
	b.out.Reset()

	err := b.flow.Run(t.Context(), "shop", "001")

	if err != nil {
		t.Fatalf("Run = %v", err)
	}
	// No clone, no handing in and no agent again: what every run takes, then the two steps that were left.
	good := b.commands()
	want := []string{good[0], good[1], good[6], good[10], good[11], good[16], good[17], b.remove()}
	if got := b.machine.Calls[first:]; !reflect.DeepEqual(got, want) {
		t.Errorf("the commands of the second run were\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	said := "    Going on where the last run of this issue stopped.\n" +
		"Ask the Git host whom the sign-in belongs to\n" +
		"    The commits of the run are written for Shop Developer.\n" +
		"Prepare the image of plain\n" +
		"Start the services\n" +
		"Check the services\n" +
		"Hand the issue to the container\n" +
		"Push the branch feat/notes\n" +
		"Open the pull request\n" +
		"    " + commandtest.PullRequest + "\n" +
		"Remove the project folder\n" +
		"✓ Issue 001 of shop is built: " + commandtest.PullRequest + "\n"
	if !strings.HasSuffix(b.out.String(), said) {
		t.Errorf("the second run said\n%s\nwant at its end\n%s", b.out.String(), said)
	}
	runs, _ := run.List(b.store, "shop", "001")
	built, _ := issue.Read(b.store, "shop", "001")
	if len(runs) != 2 || runs[0].Result != run.ResultBroken || runs[1].Result != run.ResultDone || built.State != issue.StateBuilt || !b.gone() {
		t.Errorf("the runs are %+v, the issue %q, the folder gone %v, want a broken run, a done one, the issue built and the folder gone", runs, built.State, b.gone())
	}
}

func TestTheAgentWorksAgainUntilItsCommitsAreFetched(t *testing.T) {
	b := newBench(t)
	// An agent that ends well and commits nothing: Git packs no bundle without a commit.
	pack := b.compose() + " exec --no-TTY app git bundle"
	b.machine.On(pack, commandtest.Fail(128))
	if err := b.flow.Run(t.Context(), "shop", "001"); err == nil {
		t.Fatal("Run = no error, want the fetching of the commits to fail")
	}
	first := len(b.machine.Calls)
	b.machine.On(pack, nil)

	err := b.flow.Run(t.Context(), "shop", "001")

	agent := b.compose() + " exec --no-TTY app claude"
	started := slices.ContainsFunc(b.machine.Calls[first:], func(call string) bool { return strings.HasPrefix(call, agent) })
	if err != nil || !started {
		t.Errorf("Run = %v and the agent started again: %v, want the agent to work once more", err, started)
	}
}

func TestRunRefusesAnIssueWhileAnotherOneOfTheProjectIsNotFinished(t *testing.T) {
	b := newBench(t)
	if _, err := issue.Add(b.store, "shop", "Edit notes", "Notes can be changed.", "feat/edit-notes"); err != nil {
		t.Fatalf("issue.Add = %v", err)
	}
	b.machine.On("gh pr create", commandtest.Fail(1))
	if err := b.flow.Run(t.Context(), "shop", "001"); err == nil {
		t.Fatal("Run = no error, want the pull request to fail")
	}
	commands := len(b.machine.Calls)
	b.out.Reset()

	err := b.flow.Run(t.Context(), "shop", "002")

	want := "another issue of this project is not finished: 001"
	if !errors.Is(err, flow.ErrUnfinished) || err.Error() != want {
		t.Fatalf("Run = %v, want %q", err, want)
	}
	other, _ := issue.Read(b.store, "shop", "002")
	runs, _ := run.List(b.store, "shop", "002")
	if len(b.machine.Calls) != commands || b.out.Len() != 0 || other.State != issue.StateEntered || len(runs) != 0 || b.gone() {
		t.Errorf("after the refusal there are %d commands more, Mosaic said %q, the issue 002 is %q with %d runs, the folder gone %v, want nothing done and the folder of 001 as it was",
			len(b.machine.Calls)-commands, b.out.String(), other.State, len(runs), b.gone())
	}
}

func TestRunGivesTheAgentTheIssueAsItsTask(t *testing.T) {
	b := newBench(t)
	task := ""
	b.machine.On(b.compose()+" exec --no-TTY app claude", func(_ context.Context, c command.Command) error {
		content, err := io.ReadAll(c.In)
		task = string(content)
		return err
	})

	err := b.flow.Run(t.Context(), "shop", "001")

	if err != nil || !strings.Contains(task, "# Notes\n\nA page for notes.\n") || !strings.Contains(task, "Commit all your work") {
		t.Errorf("Run = %v and the agent read %q, want the title and the description of the issue and the rules of a run", err, task)
	}
}

func TestRunStopsAnAgentThatDoesNotEndInItsTimeAndSaysSo(t *testing.T) {
	b := newBench(t)
	b.flow.AgentTime = 10 * time.Millisecond
	// An agent that works until it is stopped.
	b.machine.On(b.compose()+" exec --no-TTY app claude", func(ctx context.Context, _ command.Command) error {
		<-ctx.Done()
		return ctx.Err()
	})

	err := b.flow.Run(t.Context(), "shop", "001")

	want := "Let the agent work: the agent did not end in its time: it was stopped after 10ms"
	if !errors.Is(err, flow.ErrAgentTime) || err.Error() != want {
		t.Fatalf("Run = %v, want %q", err, want)
	}
	// The containers are stopped, so that the agent does not work on unseen. The commits are not fetched, and
	// the reason is written down.
	last := b.machine.Calls[len(b.machine.Calls)-1]
	record, _ := run.Read(b.store, "shop", "001", 1)
	if last != b.stop() || b.gone() || slices.Contains(b.machine.Calls, "git rev-parse --verify HEAD") ||
		record.Result != run.ResultBroken || record.Reason != want {
		t.Errorf("the last command was %q, the folder gone %v, the run %+v, want the stop last, the folder kept, no commit fetched and the run broken with the reason", last, b.gone(), record)
	}
}

func TestRunHandsBackAStopOfTheRunItselfAsAStopWhileTheAgentWorks(t *testing.T) {
	b := newBench(t)
	ctx, stop := context.WithCancel(t.Context())
	b.machine.On(b.compose()+" exec --no-TTY app claude", func(ctx context.Context, _ command.Command) error {
		stop()
		<-ctx.Done()
		return ctx.Err()
	})

	err := b.flow.Run(ctx, "shop", "001")

	want := "Let the agent work: Mosaic was stopped"
	if !errors.Is(err, context.Canceled) || errors.Is(err, flow.ErrAgentTime) || err.Error() != want {
		t.Errorf("Run = %v, want %q: the stop and no word about the time of the agent", err, want)
	}
}

func TestRunSaysThatAStepDidNotEndInItsTime(t *testing.T) {
	b := newBench(t)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Millisecond)
	defer cancel()
	b.machine.On(b.compose()+" up", func(ctx context.Context, _ command.Command) error {
		<-ctx.Done()
		return ctx.Err()
	})

	err := b.flow.Run(ctx, "shop", "001")

	want := "Start the services: it did not end in its time"
	if !errors.Is(err, context.DeadlineExceeded) || err.Error() != want {
		t.Errorf("Run = %v, want %q", err, want)
	}
}

func TestRunLetsTheContainerLiveHalfAnHourLongerThanTheAgentGets(t *testing.T) {
	b := newBench(t)
	b.flow.AgentTime = 60 * time.Minute
	values := ""
	// The values are gone with the folder at the end of the run: they are read while the services start.
	b.machine.On(b.compose()+" up", func(context.Context, command.Command) error {
		written, err := os.ReadFile(filepath.Join(b.path, "stack", ".env"))
		values = string(written)
		return err
	})

	err := b.flow.Run(t.Context(), "shop", "001")

	if err != nil || !strings.Contains(values, "\nMOSAIC_LIFETIME=5400\n") {
		t.Errorf("Run = %v with the values %q, want the container to live 90 minutes for an agent that gets 60", err, values)
	}
}

func TestRunHandsTheIssueToTheContainerAsAFileAndNamesItInTheTask(t *testing.T) {
	b := newBench(t)
	written, task := map[string]string{}, ""
	b.machine.On(b.compose()+" exec --no-TTY app sh -c mkdir", func(_ context.Context, c command.Command) error {
		content, err := io.ReadAll(c.In)
		written[c.Args[len(c.Args)-1]] = string(content)
		return err
	})
	b.machine.On(b.compose()+" exec --no-TTY app claude", func(_ context.Context, c command.Command) error {
		content, err := io.ReadAll(c.In)
		task = string(content)
		return err
	})

	err := b.flow.Run(t.Context(), "shop", "001")

	text := "# Notes\n\nA page for notes.\n"
	if err != nil || written["/workspace/issue/issue.md"] != text {
		t.Fatalf("Run = %v and wrote %q into the container, want the issue as %q in /workspace/issue/issue.md", err, written, text)
	}
	if !strings.Contains(task, text+"\nThe issue lies in /workspace/issue/issue.md as well.\n") {
		t.Errorf("the agent read %q, want the same text and the file that holds it", task)
	}
}

func TestRunHandsTheDocumentsOfTheIssueToTheContainerBeforeTheAgentWorks(t *testing.T) {
	b := newBench(t)
	sketch := filepath.Join(t.TempDir(), "sketch.txt")
	if err := os.WriteFile(sketch, []byte("the sketch"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := issue.AddInput(b.store, "shop", "001", sketch); err != nil {
		t.Fatalf("issue.AddInput = %v", err)
	}
	task := ""
	b.machine.On(b.compose()+" exec --no-TTY app claude", func(_ context.Context, c command.Command) error {
		content, err := io.ReadAll(c.In)
		task = string(content)
		return err
	})

	err := b.flow.Run(t.Context(), "shop", "001")

	handed := b.compose() + ` exec --no-TTY app sh -c mkdir -p "$(dirname "$1")" && cat > "$1" sh /workspace/issue/input/sketch.txt`
	at := slices.Index(b.machine.Calls, handed)
	if err != nil || at < 0 || !strings.HasPrefix(b.machine.Calls[at+1], b.compose()+" exec --no-TTY app claude") {
		t.Fatalf("Run = %v after the commands\n%s\nwant the document handed in right before the agent starts", err, strings.Join(b.machine.Calls, "\n"))
	}
	if !strings.Contains(b.out.String(), "Hand the issue to the container\nLet the agent work\n") ||
		!strings.Contains(task, "Documents of this issue lie in /workspace/issue/input:\n\n- sketch.txt\n") {
		t.Errorf("Run said\n%s\nand the agent read %q, want the step said and the document named in the task", b.out.String(), task)
	}
}

func TestRunHandsTheCertificatesTheMachineNamesToTheAgent(t *testing.T) {
	b := newBench(t)
	certificates := filepath.Join(t.TempDir(), "machine.crt")
	if err := os.WriteFile(certificates, []byte("the certificates"), 0o600); err != nil {
		t.Fatal(err)
	}
	b.flow.Getenv = func(name string) string {
		return map[string]string{"ANTHROPIC_API_KEY": "a-placeholder", "NODE_EXTRA_CA_CERTS": certificates}[name]
	}

	err := b.flow.Run(t.Context(), "shop", "001")

	want := []string{
		b.compose() + ` exec --no-TTY app sh -c mkdir -p "$(dirname "$1")" && cat > "$1" sh /tmp/mosaic/ca.crt`,
		b.compose() + " exec --no-TTY --env NODE_EXTRA_CA_CERTS=/tmp/mosaic/ca.crt app claude --print --dangerously-skip-permissions --settings /etc/mosaic/claude/settings.json --output-format stream-json --verbose",
	}
	at := slices.Index(b.machine.Calls, want[0])
	if err != nil || at < 0 || b.machine.Calls[at+1] != want[1] {
		t.Errorf("Run = %v after the commands\n%s\nwant in them\n%s", err, strings.Join(b.machine.Calls, "\n"), strings.Join(want, "\n"))
	}
}

func TestRunWritesDownThatItIsDoneAndLeavesTheIssueBuilt(t *testing.T) {
	b := newBench(t)
	during := issue.State("")
	b.machine.On(clone, func(_ context.Context, c command.Command) error {
		going, _ := issue.Read(b.store, "shop", "001")
		during = going.State
		return os.MkdirAll(c.Args[len(c.Args)-1], 0o750)
	})

	err := b.flow.Run(t.Context(), "shop", "001")

	record, read := run.Read(b.store, "shop", "001", 1)
	now := b.flow.Now()
	if err != nil || read != nil || record.Result != run.ResultDone || record.Reason != "" || !record.Started.Equal(now) || !record.Ended.Equal(now) {
		t.Errorf("Run = %v and the run reads %+v, %v, want it done without a reason, started and ended at %v", err, record, read, now)
	}
	built, _ := issue.Read(b.store, "shop", "001")
	if during != issue.StateBuilding || built.State != issue.StateBuilt || built.PullRequest != "https://example.com/team/shop/pull/7" {
		t.Errorf("the issue was %q during the run and is %+v after it, want it building and then built with its pull request", during, built)
	}
}

func TestRunWritesDownWhyItBrokeAndLeavesTheIssueBroken(t *testing.T) {
	b := newBench(t)
	b.machine.On(clone, commandtest.Fail(128))

	err := b.flow.Run(t.Context(), "shop", "001")

	record, read := run.Read(b.store, "shop", "001", 1)
	if err == nil || read != nil || record.Result != run.ResultBroken || !strings.HasPrefix(record.Reason, "Clone the repo: git ") ||
		!strings.HasSuffix(record.Reason, " ended with exit code 128") || record.Ended.IsZero() {
		t.Errorf("Run = %v and the run reads %+v, %v, want it broken with the failed step as its reason", err, record, read)
	}
	if left, _ := issue.Read(b.store, "shop", "001"); left.State != issue.StateBroken || left.PullRequest != "" {
		t.Errorf("the issue is %+v, want it broken without a pull request", left)
	}
}

func TestRunWritesDownTheEndOfRunsThatNeverEnded(t *testing.T) {
	b := newBench(t)
	// As after a hard stop of Mosaic: a second issue says building, and its run has no end.
	left, err := issue.Add(b.store, "shop", "Edit notes", "Notes can be changed.", "feat/edit-notes")
	if err != nil {
		t.Fatalf("issue.Add = %v", err)
	}
	left.State = issue.StateBuilding
	if err := issue.Save(b.store, "shop", left); err != nil {
		t.Fatalf("issue.Save = %v", err)
	}
	if _, err := run.Add(b.store, "shop", "002", b.flow.Now()); err != nil {
		t.Fatalf("run.Add = %v", err)
	}

	err = b.flow.Run(t.Context(), "shop", "001")

	settled, _ := issue.Read(b.store, "shop", "002")
	record, read := run.Read(b.store, "shop", "002", 1)
	if err != nil || read != nil || settled.State != issue.StateBroken || record.Result != run.ResultBroken ||
		record.Reason != "Mosaic ended before the run did" || record.Ended.IsZero() {
		t.Errorf("Run = %v, the issue 002 is %q and its run reads %+v, %v, want both broken with the reason written down", err, settled.State, record, read)
	}
	said := "    Issue 002 was left building by a run that never ended: it is broken now.\n"
	if !strings.Contains(b.out.String(), said) {
		t.Errorf("Run said\n%s\nwant in it\n%s", b.out.String(), said)
	}
	// The issue that was run is not touched by it.
	if built, _ := issue.Read(b.store, "shop", "001"); built.State != issue.StateBuilt {
		t.Errorf("the issue 001 is %q, want it built", built.State)
	}
}

func TestRunLeavesIssuesAloneThatNoRunLeftBehind(t *testing.T) {
	b := newBench(t)
	other, err := issue.Add(b.store, "shop", "Edit notes", "Notes can be changed.", "feat/edit-notes")
	if err != nil {
		t.Fatalf("issue.Add = %v", err)
	}

	err = b.flow.Run(t.Context(), "shop", "001")

	after, _ := issue.Read(b.store, "shop", "002")
	if err != nil || after != other || strings.Contains(b.out.String(), "left building") {
		t.Errorf("Run = %v, the issue 002 reads %+v and Mosaic said\n%s\nwant the issue as it was and no word about it", err, after, b.out.String())
	}
}

func TestRunRefusesAnIssueThatIsBuiltAlready(t *testing.T) {
	b := newBench(t)
	if err := b.flow.Run(t.Context(), "shop", "001"); err != nil {
		t.Fatalf("Run = %v", err)
	}
	commands := len(b.machine.Calls)
	b.out.Reset()

	err := b.flow.Run(t.Context(), "shop", "001")

	want := "the issue is built already: 001 has the pull request " + commandtest.PullRequest + ", and a change to it is a further issue"
	if !errors.Is(err, flow.ErrBuilt) || err.Error() != want {
		t.Fatalf("Run = %v, want %q", err, want)
	}
	// Nothing is started, said or written down for it.
	runs, _ := run.List(b.store, "shop", "001")
	built, _ := issue.Read(b.store, "shop", "001")
	if len(b.machine.Calls) != commands || b.out.Len() != 0 || len(runs) != 1 || built.State != issue.StateBuilt {
		t.Errorf("after the refusal there are %d commands more, Mosaic said %q, the issue has %d runs and is %q, want nothing done and the issue as it was",
			len(b.machine.Calls)-commands, b.out.String(), len(runs), built.State)
	}
}

func TestABrokenIssueIsRunAgainUnderTheNextNumber(t *testing.T) {
	b := newBench(t)
	b.machine.On(clone, commandtest.Fail(128))
	if err := b.flow.Run(t.Context(), "shop", "001"); err == nil {
		t.Fatal("Run = no error, want the clone to fail")
	}
	// Git makes the folder it clones into, as on a machine that reaches the repo again.
	b.machine.On(clone, func(_ context.Context, c command.Command) error {
		return os.MkdirAll(c.Args[len(c.Args)-1], 0o750)
	})

	err := b.flow.Run(t.Context(), "shop", "001")

	runs, list := run.List(b.store, "shop", "001")
	built, _ := issue.Read(b.store, "shop", "001")
	if err != nil || list != nil || len(runs) != 2 || runs[0].Result != run.ResultBroken || runs[1].Result != run.ResultDone || built.State != issue.StateBuilt {
		t.Errorf("Run = %v with the runs %+v, %v, and the issue %q, want a broken first run, a second one that is done and the issue built", err, runs, list, built.State)
	}
}

func TestRunOpensNoSecondPullRequestForAnIssueThatHasOne(t *testing.T) {
	b := newBench(t)
	had, err := issue.Read(b.store, "shop", "001")
	if err != nil {
		t.Fatalf("issue.Read = %v", err)
	}
	had.PullRequest = "https://example.com/team/shop/pull/3"
	if err := issue.Save(b.store, "shop", had); err != nil {
		t.Fatalf("issue.Save = %v", err)
	}

	err = b.flow.Run(t.Context(), "shop", "001")

	said := "Open the pull request\n    It is open already: https://example.com/team/shop/pull/3\n"
	if err != nil || !strings.Contains(b.out.String(), said) {
		t.Errorf("Run = %v and said\n%s\nwant in it\n%s", err, b.out.String(), said)
	}
	for _, call := range b.machine.Calls {
		if strings.HasPrefix(call, "gh pr create") {
			t.Errorf("the command %q ran, want no second pull request: the push added the commits to the first", call)
		}
	}
}

func TestRunStartsNothingWhenTheImageCannotBeBuilt(t *testing.T) {
	// A Docker that does not answer looks the same: it ends the question for the image with 1, and the build too.
	b := newBench(t)
	b.machine.On(inspect, commandtest.Fail(1))
	b.machine.On(build, commandtest.Fail(1))

	err := b.flow.Run(t.Context(), "shop", "001")

	if err == nil || err.Error() != "Prepare the image of plain: docker ended with exit code 1" || command.Code(err) != 1 || len(b.machine.Calls) != 3 {
		t.Errorf("Run = %v after %d commands, want the failed build named after 3 commands: no folder was made, so none is removed", err, len(b.machine.Calls))
	}
}

func TestRunStopsTheServicesAlsoWhenItIsStoppedItself(t *testing.T) {
	b := newBench(t)
	ctx, stop := context.WithCancel(t.Context())
	alive := false
	b.machine.On(b.stop(), func(ctx context.Context, _ command.Command) error {
		alive = ctx.Err() == nil
		return nil
	})
	// The developer stops Mosaic while the services start.
	b.machine.On(b.compose()+" up", func(ctx context.Context, _ command.Command) error {
		stop()
		return ctx.Err()
	})

	err := b.flow.Run(ctx, "shop", "001")

	if !errors.Is(err, context.Canceled) {
		t.Errorf("Run = %v, want the stop handed back", err)
	}
	if last := b.machine.Calls[len(b.machine.Calls)-1]; last != b.stop() || !alive || b.gone() {
		t.Errorf("the last command was %q, in time left: %v, the folder gone %v, want the services stopped with time of its own and the folder kept", last, alive, b.gone())
	}
}

func TestRunSaysBothWhenTheServicesCannotBeStoppedAfterAFailure(t *testing.T) {
	b := newBench(t)
	b.machine.On(clone, commandtest.Fail(128))
	b.machine.On(b.stop(), commandtest.Fail(1))

	err := b.flow.Run(t.Context(), "shop", "001")

	if err == nil || !strings.Contains(err.Error(), "Clone the repo: ") || !strings.Contains(err.Error(), "Stop the services: ") {
		t.Errorf("Run = %v, want the failed clone and the failed stop both named", err)
	}
}

func TestRunLeavesTheIssueBuiltWhenOnlyTheRemovalFails(t *testing.T) {
	b := newBench(t)
	during := issue.Issue{}
	b.machine.On(b.remove(), func(ctx context.Context, c command.Command) error {
		during, _ = issue.Read(b.store, "shop", "001")
		return commandtest.Fail(1)(ctx, c)
	})

	err := b.flow.Run(t.Context(), "shop", "001")

	if err == nil || !strings.HasPrefix(err.Error(), "Remove the project folder: ") || strings.Contains(b.out.String(), "✓") {
		t.Fatalf("Run = %v and said\n%s\nwant the removal named and no success said", err, b.out.String())
	}
	// The issue is written down as built as soon as its pull request is open, before the removal.
	if during.State != issue.StateBuilt || during.PullRequest != commandtest.PullRequest {
		t.Errorf("during the removal the issue is %+v, want it built with its pull request", during)
	}
	built, _ := issue.Read(b.store, "shop", "001")
	record, _ := run.Read(b.store, "shop", "001", 1)
	if built.State != issue.StateBuilt || built.PullRequest != commandtest.PullRequest ||
		record.Result != run.ResultBroken || !strings.HasPrefix(record.Reason, "Remove the project folder: ") || b.gone() {
		t.Errorf("the issue is %+v, the run %+v, the folder gone %v, want the issue built, the run broken by the removal and the folder kept", built, record, b.gone())
	}
}

func TestTheNextIssueTakesAwayWhatABuiltIssueLeft(t *testing.T) {
	b := newBench(t)
	if _, err := issue.Add(b.store, "shop", "Edit notes", "Notes can be changed.", "feat/edit-notes"); err != nil {
		t.Fatalf("issue.Add = %v", err)
	}
	b.machine.On(b.remove(), commandtest.Fail(1))
	if err := b.flow.Run(t.Context(), "shop", "001"); err == nil {
		t.Fatal("Run = no error, want the removal to fail")
	}
	b.machine.On(b.remove(), nil)
	b.out.Reset()

	err := b.flow.Run(t.Context(), "shop", "002")

	said := "Remove what issue 001 left\n"
	built, _ := issue.Read(b.store, "shop", "002")
	if err != nil || !strings.Contains(b.out.String(), said) || strings.Contains(b.out.String(), "Going on") || built.State != issue.StateBuilt || !b.gone() {
		t.Errorf("Run = %v, said\n%s\nthe issue 002 is %q, the folder gone %v, want %q said, the issue built and the folder gone", err, b.out.String(), built.State, b.gone(), said)
	}
}

func TestRunEndsWhenWhatABuiltIssueLeftCannotBeTakenAway(t *testing.T) {
	b := newBench(t)
	if _, err := issue.Add(b.store, "shop", "Edit notes", "Notes can be changed.", "feat/edit-notes"); err != nil {
		t.Fatalf("issue.Add = %v", err)
	}
	b.machine.On(b.remove(), commandtest.Fail(1))
	if err := b.flow.Run(t.Context(), "shop", "001"); err == nil {
		t.Fatal("Run = no error, want the removal to fail")
	}

	err := b.flow.Run(t.Context(), "shop", "002")

	// The run of 002 has not started: it is not written down, and the issue stands as it was.
	runs, _ := run.List(b.store, "shop", "002")
	waiting, _ := issue.Read(b.store, "shop", "002")
	if err == nil || !strings.HasPrefix(err.Error(), "Remove what issue 001 left: ") || len(runs) != 0 || waiting.State != issue.StateEntered {
		t.Errorf("Run = %v, the issue 002 has %d runs and is %q, want the removal named, no run and the issue entered", err, len(runs), waiting.State)
	}
}

func TestRunRefusesWhatCannotBeRunBeforeItTouchesAnything(t *testing.T) {
	cases := []struct {
		name, project, issue string
		want                 error
	}{
		{"a name that cannot name a folder", "../shop", "001", project.ErrName},
		{"a project Mosaic does not hold", "blog", "001", project.ErrNoProject},
		{"an issue the project does not hold", "shop", "007", issue.ErrNoIssue},
		{"an issue number that is none", "shop", "../001", issue.ErrNumber},
		{"a machine without a sign-in of the agent", "shop", "001", agent.ErrSignIn},
	}
	for _, c := range cases {
		b := newBench(t)
		if errors.Is(c.want, agent.ErrSignIn) {
			b.flow.Getenv = func(string) string { return "" }
		}

		err := b.flow.Run(t.Context(), c.project, c.issue)

		_, logs := os.Stat(filepath.Join(b.root, "logs"))
		_, work := os.Stat(b.work)
		runs, _ := run.List(b.store, "shop", "001")
		entered, _ := issue.Read(b.store, "shop", "001")
		if !errors.Is(err, c.want) || len(b.machine.Calls) != 0 || b.out.Len() != 0 || !os.IsNotExist(logs) || !os.IsNotExist(work) ||
			len(runs) != 0 || entered.State != issue.StateEntered {
			t.Errorf("%s: Run = %v after the commands %q, said %q, logs: %v, work: %v, runs: %d, the issue %q, want %v and nothing done, said, logged, locked or written down",
				c.name, err, b.machine.Calls, b.out.String(), logs, work, len(runs), entered.State, c.want)
		}
	}
}

func TestRunRefusesAProjectThatIsBeingWorkedOn(t *testing.T) {
	b := newBench(t)
	unlock, err := run.Lock(b.store, "shop")
	if err != nil {
		t.Fatalf("Lock = %v", err)
	}

	busy := b.flow.Run(t.Context(), "shop", "001")
	if err := unlock(); err != nil {
		t.Fatalf("unlock = %v", err)
	}
	free := b.flow.Run(t.Context(), "shop", "001")

	if !errors.Is(busy, run.ErrBusy) || free != nil {
		t.Errorf("Run = %v while the project is taken and %v once it is free, want %v and no error", busy, free, run.ErrBusy)
	}
}

func TestRunGivesTheProjectFreeAgainAfterAFailure(t *testing.T) {
	b := newBench(t)
	b.machine.On(clone, commandtest.Fail(128))
	if err := b.flow.Run(t.Context(), "shop", "001"); err == nil {
		t.Fatal("Run = no error, want the clone to fail")
	}

	unlock, err := run.Lock(b.store, "shop")

	if err != nil {
		t.Fatalf("Lock = %v after a failed run, want the project free", err)
	}
	if err := unlock(); err != nil {
		t.Errorf("unlock = %v", err)
	}
}

func TestRemoveTakesAwayWhatARunOfTheIssueLeftAndDeletesTheIssue(t *testing.T) {
	b := newBench(t)
	b.machine.On("gh pr create", commandtest.Fail(1))
	if err := b.flow.Run(t.Context(), "shop", "001"); err == nil {
		t.Fatal("Run = no error, want the pull request to fail")
	}
	commands := len(b.machine.Calls)
	b.out.Reset()

	err := b.flow.Remove(t.Context(), "shop", "001")

	if want := "Remove the project folder\n✓ Issue 001 of shop is removed\n"; err != nil || b.out.String() != want {
		t.Fatalf("Remove = %v and said %q, want %q", err, b.out.String(), want)
	}
	if got := b.machine.Calls[commands:]; !reflect.DeepEqual(got, []string{b.remove()}) {
		t.Errorf("the commands were %q, want only the removal of the containers", got)
	}
	_, held := issue.Read(b.store, "shop", "001")
	if !errors.Is(held, issue.ErrNoIssue) || !b.gone() {
		t.Errorf("the issue gives %v, the folder gone %v, want the issue deleted and the folder gone", held, b.gone())
	}
}

func TestAfterARemovalTheNextIssueOfTheProjectRuns(t *testing.T) {
	b := newBench(t)
	if _, err := issue.Add(b.store, "shop", "Edit notes", "Notes can be changed.", "feat/edit-notes"); err != nil {
		t.Fatalf("issue.Add = %v", err)
	}
	b.machine.On("gh pr create", commandtest.Fail(1))
	if err := b.flow.Run(t.Context(), "shop", "001"); err == nil {
		t.Fatal("Run = no error, want the pull request to fail")
	}
	if err := b.flow.Remove(t.Context(), "shop", "001"); err != nil {
		t.Fatalf("Remove = %v", err)
	}
	b.machine.On("gh pr create", commandtest.Print(commandtest.PullRequest+"\n"))

	err := b.flow.Run(t.Context(), "shop", "002")

	if built, _ := issue.Read(b.store, "shop", "002"); err != nil || built.State != issue.StateBuilt {
		t.Errorf("Run = %v and the issue 002 is %q, want it built", err, built.State)
	}
}

func TestRemoveDeletesAnIssueNoRunLeftAnythingOf(t *testing.T) {
	b := newBench(t)

	err := b.flow.Remove(t.Context(), "shop", "001")

	_, held := issue.Read(b.store, "shop", "001")
	if want := "✓ Issue 001 of shop is removed\n"; err != nil || b.out.String() != want || len(b.machine.Calls) != 0 || !errors.Is(held, issue.ErrNoIssue) {
		t.Errorf("Remove = %v, said %q after the commands %q, the issue gives %v, want %q, no command and the issue deleted", err, b.out.String(), b.machine.Calls, held, want)
	}
}

func TestRemoveLeavesTheFolderOfAnotherIssueAlone(t *testing.T) {
	b := newBench(t)
	if _, err := issue.Add(b.store, "shop", "Edit notes", "Notes can be changed.", "feat/edit-notes"); err != nil {
		t.Fatalf("issue.Add = %v", err)
	}
	b.machine.On("gh pr create", commandtest.Fail(1))
	if err := b.flow.Run(t.Context(), "shop", "001"); err == nil {
		t.Fatal("Run = no error, want the pull request to fail")
	}
	commands := len(b.machine.Calls)

	err := b.flow.Remove(t.Context(), "shop", "002")

	_, held := issue.Read(b.store, "shop", "002")
	if err != nil || len(b.machine.Calls) != commands || b.gone() || !errors.Is(held, issue.ErrNoIssue) {
		t.Errorf("Remove = %v after %d commands more, the folder gone %v, the issue gives %v, want the issue 002 deleted and the folder of 001 untouched",
			err, len(b.machine.Calls)-commands, b.gone(), held)
	}
}

func TestRemoveRefusesAnIssueThatIsBuilt(t *testing.T) {
	b := newBench(t)
	if err := b.flow.Run(t.Context(), "shop", "001"); err != nil {
		t.Fatalf("Run = %v", err)
	}

	err := b.flow.Remove(t.Context(), "shop", "001")

	want := "a built issue cannot be removed: 001 has the pull request " + commandtest.PullRequest
	if _, held := issue.Read(b.store, "shop", "001"); !errors.Is(err, flow.ErrKept) || err.Error() != want || held != nil {
		t.Errorf("Remove = %v and the issue gives %v, want %q and the issue kept", err, held, want)
	}
}

func TestRemoveRefusesWhatMosaicDoesNotHoldAndAProjectThatIsBeingWorkedOn(t *testing.T) {
	b := newBench(t)

	if err := b.flow.Remove(t.Context(), "blog", "001"); !errors.Is(err, project.ErrNoProject) {
		t.Errorf("Remove = %v for a project Mosaic does not hold, want %v", err, project.ErrNoProject)
	}
	if err := b.flow.Remove(t.Context(), "shop", "007"); !errors.Is(err, issue.ErrNoIssue) {
		t.Errorf("Remove = %v for an issue the project does not hold, want %v", err, issue.ErrNoIssue)
	}
	unlock, err := run.Lock(b.store, "shop")
	if err != nil {
		t.Fatalf("Lock = %v", err)
	}
	busy := b.flow.Remove(t.Context(), "shop", "001")
	if err := unlock(); err != nil {
		t.Fatalf("unlock = %v", err)
	}
	if _, held := issue.Read(b.store, "shop", "001"); !errors.Is(busy, run.ErrBusy) || held != nil {
		t.Errorf("Remove = %v while the project is taken and the issue gives %v, want %v and the issue kept", busy, held, run.ErrBusy)
	}
}
