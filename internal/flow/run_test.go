package flow_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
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
	"github.com/agentic-software-engineers/mosaic/internal/stack"
	"github.com/agentic-software-engineers/mosaic/internal/store"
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

// start is the commit the repo of the tests stands at when the agent starts.
const start = "0123456789abcdef0123456789abcdef01234567"

// shop is the project the tests run.
func shop() project.Project {
	return project.Project{
		Name:  "shop",
		Repo:  "https://example.com/team/shop.git",
		Host:  "github",
		Stack: "plain",
		Agent: "claude",
	}
}

// newBench is a bench that holds the project shop with the issue 001. Its machine has the image of the stack,
// clones into the work folder and finds a commit in the repo.
func newBench(t *testing.T) *bench {
	t.Helper()
	root := t.TempDir()
	s := store.Open(root)
	machine := &commandtest.Fake{}
	out := &bytes.Buffer{}
	name, err := image.Name("plain")
	if err != nil {
		t.Fatalf("image.Name = %v", err)
	}
	opened, err := folder.Open(s, shop(), name, machine)
	if err != nil {
		t.Fatalf("folder.Open = %v", err)
	}
	if err := project.Add(s, shop()); err != nil {
		t.Fatalf("project.Add = %v", err)
	}
	if _, err := issue.Add(s, "shop", "Notes", "A page for notes.", "feat/notes"); err != nil {
		t.Fatalf("issue.Add = %v", err)
	}
	machine.On(account, commandtest.Print("12345\nshop-dev\nShop Developer\n"))
	machine.On("git rev-parse --verify HEAD", commandtest.Print(start+"\n"))
	machine.On("gh pr create", commandtest.Print("https://example.com/team/shop/pull/7\n"))
	// Git writes the bundle it packs.
	machine.On("git bundle create", func(_ context.Context, c command.Command) error {
		return os.WriteFile(c.Args[3], []byte("the commits of the branch"), 0o600)
	})
	// Git makes the folder it clones into.
	machine.On(clone, func(_ context.Context, c command.Command) error {
		return os.MkdirAll(c.Args[len(c.Args)-1], 0o750)
	})
	return &bench{
		flow: flow.Flow{
			Store:  s,
			Runner: machine,
			Out:    out,
			Now:    func() time.Time { return time.Date(2026, 12, 10, 8, 15, 30, 0, time.UTC) },
			// The machine holds a sign-in of the agent, and no certificates of its own.
			Getenv:    func(name string) string { return map[string]string{"CLAUDE_CODE_OAUTH_TOKEN": "a-placeholder"}[name] },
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
	remove := "docker compose --project-name " + b.name + " down --volumes --remove-orphans"
	return []string{
		"gh api --hostname example.com user --jq .id, .login, (.name // .login)",
		"docker image inspect --format {{.Id}} " + b.image,
		remove,
		clone + " --quiet https://example.com/team/shop.git " + filepath.Join(b.path, "repo"),
		"git rev-parse --verify --quiet HEAD",
		"git rev-parse --verify --quiet refs/remotes/origin/feat/notes",
		"git switch --quiet feat/notes",
		compose + " up --detach --wait --wait-timeout 120",
		"git bundle create --quiet " + filepath.Join(b.path, "stack", "in.bundle") + " feat/notes",
		compose + ` exec --no-TTY app sh -c mkdir -p "$(dirname "$1")" && cat > "$1" sh /tmp/mosaic/in.bundle`,
		compose + ` exec --no-TTY app sh -c git clone --quiet --branch "$1" /tmp/mosaic/in.bundle /workspace && rm /tmp/mosaic/in.bundle sh feat/notes`,
		compose + " exec --no-TTY app mosaic check",
		compose + " exec --no-TTY app claude --print --dangerously-skip-permissions --settings /etc/mosaic/claude/settings.json --output-format stream-json --verbose",
		"git rev-parse --verify HEAD",
		compose + " exec --no-TTY app git bundle create --quiet /tmp/mosaic/out.bundle " + start + "..feat/notes",
		compose + " exec --no-TTY app cat /tmp/mosaic/out.bundle",
		"git -c core.hooksPath=/dev/null pull --quiet --ff-only " + filepath.Join(b.path, "stack", "out.bundle") + " feat/notes",
		clone[:len(clone)-len("clone")] + "-c core.hooksPath=/dev/null push --quiet origin refs/heads/feat/notes:refs/heads/feat/notes",
		"gh pr create --head feat/notes --title=Notes --body-file " + filepath.Join(b.root, "projects", "shop", "issues", "001", "issue.md"),
		remove,
	}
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
	if err != nil || !reflect.DeepEqual(got, shop()) {
		t.Errorf("the store holds %+v, %v, want the project as it was: %+v", got, err, shop())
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
		"Remove what an earlier attempt left\n" +
		"Clone the repo\n" +
		"Take the branch feat/notes\n" +
		"Start the services\n" +
		"Hand the code to the container\n" +
		"Check the services\n" +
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

	if !errors.Is(err, folder.ErrEmpty) || !strings.HasPrefix(err.Error(), "Clone the repo: ") || !b.gone() || len(b.machine.Calls) != 6 {
		t.Errorf("Run = %v after %d commands, the folder gone %v, want the empty repo named at the clone, nothing started and the folder gone", err, len(b.machine.Calls), b.gone())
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

func TestRunEndsAtTheStepThatFailsAndTakesAwayWhatItMade(t *testing.T) {
	cases := []struct {
		name string
		// fails is the start of the command that fails, step is the step the error names.
		fails, step string
		// ran is how many commands of a good run ran before the removal at the end.
		ran int
	}{
		{"the clone", clone, "Clone the repo", 4},
		{"the look for a commit", head, "Clone the repo", 5},
		{"the look for the branch", known, "Take the branch feat/notes", 6},
		{"the switch to the branch", "git switch", "Take the branch feat/notes", 7},
		{"the start of the services", "COMPOSE up", "Start the services", 8},
		{"the packing of the code", "git bundle create", "Hand the code to the container", 9},
		{"the writing into the container", "COMPOSE exec --no-TTY app sh -c mkdir", "Hand the code to the container", 10},
		{"the clone in the container", "COMPOSE exec --no-TTY app sh -c git clone", "Hand the code to the container", 11},
		{"the check of the services", "COMPOSE exec --no-TTY app mosaic check", "Check the services", 12},
		{"the work of the agent", "COMPOSE exec --no-TTY app claude", "Let the agent work", 13},
		{"the question for the commit", "git rev-parse --verify HEAD", "Fetch the commits of the agent", 14},
		{"the packing of the commits", "COMPOSE exec --no-TTY app git bundle", "Fetch the commits of the agent", 15},
		{"the reading of the bundle", "COMPOSE exec --no-TTY app cat", "Fetch the commits of the agent", 16},
		{"the taking of the commits", "git -c core.hooksPath=/dev/null pull", "Fetch the commits of the agent", 17},
		{"the push", "git -c credential.helper= -c credential.helper=!gh auth git-credential -c core.hooksPath", "Push the branch feat/notes", 18},
		{"the pull request", "gh pr create", "Open the pull request", 19},
	}
	for _, c := range cases {
		b := newBench(t)
		b.machine.On(strings.Replace(c.fails, "COMPOSE", b.compose(), 1), commandtest.Fail(42))

		err := b.flow.Run(t.Context(), "shop", "001")

		if err == nil || !strings.HasPrefix(err.Error(), c.step+": ") || command.Code(err) != 42 {
			t.Errorf("%s: Run = %v, want the step %q named with the exit code 42", c.name, err, c.step)
		}
		good := b.commands()
		want := slices.Concat(good[:c.ran], good[len(good)-1:])
		if !reflect.DeepEqual(b.machine.Calls, want) {
			t.Errorf("%s: the commands were\n%s\nwant\n%s", c.name, strings.Join(b.machine.Calls, "\n"), strings.Join(want, "\n"))
		}
		if !b.gone() || strings.Contains(b.out.String(), "✓") {
			t.Errorf("%s: the folder gone %v, said\n%s\nwant the folder gone and no success said", c.name, b.gone(), b.out.String())
		}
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
	// The folder is taken away, the commits are not fetched, and the reason is written down.
	last := b.machine.Calls[len(b.machine.Calls)-1]
	record, _ := run.Read(b.store, "shop", "001", 1)
	if !strings.HasSuffix(last, "down --volumes --remove-orphans") || !b.gone() || slices.Contains(b.machine.Calls, "git rev-parse --verify HEAD") ||
		record.Result != run.ResultBroken || record.Reason != want {
		t.Errorf("the last command was %q, the folder gone %v, the run %+v, want the removal last, no commit fetched and the run broken with the reason", last, b.gone(), record)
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

	if !errors.Is(err, context.Canceled) || errors.Is(err, flow.ErrAgentTime) {
		t.Errorf("Run = %v, want the stop and no word about the time of the agent", err)
	}
}

func TestTheContainerOfPlainLivesLongerThanTheAgentGets(t *testing.T) {
	files, err := stack.Files("plain")
	if err != nil {
		t.Fatalf("Files = %v", err)
	}
	services, err := fs.ReadFile(files, "compose.yaml")
	if err != nil {
		t.Fatalf("the services give %v", err)
	}

	found := regexp.MustCompile(`command: \["sleep", "([0-9]+)"\]`).FindSubmatch(services)

	if found == nil {
		t.Fatalf("the services of plain name no time the container lives")
	}
	seconds, err := strconv.Atoi(string(found[1]))
	if lives := time.Duration(seconds) * time.Second; err != nil || lives != 90*time.Minute || lives <= flow.AgentTime {
		t.Errorf("the container lives %s, %v, and the agent gets %s, want 90 minutes for the container and less for the agent", lives, err, flow.AgentTime)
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

	handed := b.compose() + ` exec --no-TTY app sh -c mkdir -p "$(dirname "$1")" && cat > "$1" sh /tmp/mosaic/input/sketch.txt`
	at := slices.Index(b.machine.Calls, handed)
	if err != nil || at < 0 || !strings.HasPrefix(b.machine.Calls[at+1], b.compose()+" exec --no-TTY app claude") {
		t.Fatalf("Run = %v after the commands\n%s\nwant the document handed in right before the agent starts", err, strings.Join(b.machine.Calls, "\n"))
	}
	if !strings.Contains(b.out.String(), "Hand the documents of the issue to the container\nLet the agent work\n") ||
		!strings.Contains(task, "Documents of this issue lie in /tmp/mosaic/input:\n\n- sketch.txt\n") {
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
	if err != nil || read != nil || record.Result != run.ResultDone || record.Reason != "" || record.Ended.Before(record.Started) ||
		record.Branch != "feat/notes" || record.PullRequest != "https://example.com/team/shop/pull/7" {
		t.Errorf("Run = %v and the run reads %+v, %v, want it done with its branch and its pull request", err, record, read)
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
		!strings.HasSuffix(record.Reason, " ended with exit code 128") || record.Ended.IsZero() || record.PullRequest != "" {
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
	if _, err := run.Add(b.store, "shop", "002"); err != nil {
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

func TestASecondRunOfAnIssueGetsTheNextNumberAndAddsToItsPullRequest(t *testing.T) {
	b := newBench(t)
	if err := b.flow.Run(t.Context(), "shop", "001"); err != nil {
		t.Fatalf("Run = %v", err)
	}
	b.out.Reset()

	err := b.flow.Run(t.Context(), "shop", "001")

	runs, list := run.List(b.store, "shop", "001")
	said := "Open the pull request\n    It is open already: https://example.com/team/shop/pull/7\n"
	if err != nil || list != nil || len(runs) != 2 || runs[1].Number != 2 || !strings.Contains(b.out.String(), said) {
		t.Errorf("Run = %v with the runs %+v, %v, and said\n%s\nwant a second run that names the pull request of the first", err, runs, list, b.out.String())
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

	if err == nil || !strings.HasPrefix(err.Error(), "Prepare the image of plain: docker build ") || command.Code(err) != 1 || len(b.machine.Calls) != 3 {
		t.Errorf("Run = %v after %d commands, want the failed build named after 3 commands: no folder was made, so none is removed", err, len(b.machine.Calls))
	}
}

func TestRunRemovesTheFolderAlsoWhenItIsStopped(t *testing.T) {
	b := newBench(t)
	ctx, stop := context.WithCancel(t.Context())
	alive := false
	b.machine.On(down, func(ctx context.Context, c command.Command) error {
		if c.Args[len(c.Args)-1] == "--remove-orphans" {
			alive = ctx.Err() == nil
		}
		return nil
	})
	// The developer stops Mosaic while the services start. Added last, so it answers before the rule above.
	b.machine.On(b.compose(), func(ctx context.Context, _ command.Command) error {
		stop()
		return ctx.Err()
	})

	err := b.flow.Run(ctx, "shop", "001")

	if !errors.Is(err, context.Canceled) {
		t.Errorf("Run = %v, want the stop handed back", err)
	}
	if last := b.machine.Calls[len(b.machine.Calls)-1]; !strings.HasSuffix(last, "down --volumes --remove-orphans") || !alive {
		t.Errorf("the last command was %q, in time left: %v, want the removal with time of its own", last, alive)
	}
}

func TestRunFailsWhenTheFolderCouldNotBeRemoved(t *testing.T) {
	b := newBench(t)
	removals := 0
	b.machine.On("docker compose --project-name "+b.name+" down", func(ctx context.Context, c command.Command) error {
		removals++
		// The removal before the clone goes well, the one at the end does not.
		if removals == 2 {
			return commandtest.Fail(1)(ctx, c)
		}
		return nil
	})

	err := b.flow.Run(t.Context(), "shop", "001")

	if err == nil || !strings.HasPrefix(err.Error(), "Remove the project folder: ") || strings.Contains(b.out.String(), "✓") {
		t.Errorf("Run = %v and said\n%s\nwant the removal named and no success said", err, b.out.String())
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
