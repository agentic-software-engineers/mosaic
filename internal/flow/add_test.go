package flow_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agentic-software-engineers/mosaic/internal/command"
	"github.com/agentic-software-engineers/mosaic/internal/commandtest"
	"github.com/agentic-software-engineers/mosaic/internal/flow"
	"github.com/agentic-software-engineers/mosaic/internal/folder"
	"github.com/agentic-software-engineers/mosaic/internal/host"
	"github.com/agentic-software-engineers/mosaic/internal/image"
	"github.com/agentic-software-engineers/mosaic/internal/project"
	"github.com/agentic-software-engineers/mosaic/internal/run"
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
	dockerVersion = "docker version"
	signIn        = "gh auth status"
	inspect       = "docker image inspect"
	build         = "docker build"
	clone         = "git -c credential.helper= -c credential.helper=!gh auth git-credential clone"
	head          = "git rev-parse"
	push          = "git -c credential.helper= -c credential.helper=!gh auth git-credential push"
	lay           = "docker run --rm --volume"
	down          = "docker compose --project-name"
)

// shop is the project the tests add.
func shop() project.Project {
	return project.Project{
		Name:    "shop",
		Repo:    "https://example.com/team/shop.git",
		Host:    "github",
		Stack:   "laravel-php",
		Options: map[string]string{"kit": "react"},
	}
}

// newBench is a bench whose machine has the image of the stack, clones into the work folder and finds a commit in
// the repo.
func newBench(t *testing.T) *bench {
	t.Helper()
	root := t.TempDir()
	s := store.Open(root)
	machine := &commandtest.Fake{}
	out := &bytes.Buffer{}
	name, err := image.Name("laravel-php")
	if err != nil {
		t.Fatalf("image.Name = %v", err)
	}
	opened, err := folder.Open(s, shop(), name, machine)
	if err != nil {
		t.Fatalf("folder.Open = %v", err)
	}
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
		},
		store: s, root: root, machine: machine, out: out,
		work: filepath.Join(root, "work"), path: opened.Path, image: name, name: opened.Name,
	}
}

// commands are the commands of an adding that goes well, with the image there and a repo that has a commit.
func (b *bench) commands() []string {
	compose := "docker compose --project-name " + b.name + " --project-directory . --env-file .mosaic/.env --file .mosaic/compose.yaml"
	remove := "docker compose --project-name " + b.name + " down --volumes --remove-orphans"
	return []string{
		"docker version --format {{.Server.Version}}",
		"gh auth status --hostname example.com",
		"docker image inspect --format {{.Id}} " + b.image,
		remove,
		clone + " --quiet https://example.com/team/shop.git " + b.path,
		"git rev-parse --verify --quiet HEAD",
		push + " --dry-run --quiet origin HEAD:refs/heads/mosaic-probe",
		"docker run --rm --volume " + b.path + ":/workspace --env MOSAIC_PROJECT=shop --env MOSAIC_IMAGE=" + b.image +
			" --env MOSAIC_OPTION_KIT=react " + b.image + " mosaic lay",
		compose + " up --detach --wait --wait-timeout 120",
		compose + " exec --no-TTY app mosaic check",
		remove,
	}
}

// saved reports whether the store holds the project shop.
func (b *bench) saved() bool {
	_, err := project.Read(b.store, "shop")
	return err == nil
}

// gone reports whether the work folder of the project is gone.
func (b *bench) gone() bool {
	_, err := os.Stat(b.path)
	return os.IsNotExist(err)
}

func TestAddOpensTheProjectOnceAndSavesIt(t *testing.T) {
	b := newBench(t)

	err := b.flow.Add(t.Context(), shop())

	if err != nil {
		t.Fatalf("Add = %v", err)
	}
	if want := b.commands(); !reflect.DeepEqual(b.machine.Calls, want) {
		t.Errorf("the commands were\n%s\nwant\n%s", strings.Join(b.machine.Calls, "\n"), strings.Join(want, "\n"))
	}
	got, err := project.Read(b.store, "shop")
	if err != nil || !reflect.DeepEqual(got, shop()) {
		t.Errorf("the store holds %+v, %v, want %+v", got, err, shop())
	}
	if !b.gone() {
		t.Error("the work folder is still there after the adding")
	}
}

func TestAddSaysWhatItDoesWhileItDoesIt(t *testing.T) {
	b := newBench(t)

	err := b.flow.Add(t.Context(), shop())

	want := "Adding shop (laravel-php, kit react)\n" +
		"    log: " + filepath.Join(b.root, "logs", "20261210-081530-shop-add.log") + "\n" +
		"Check Docker and the sign-in\n" +
		"Prepare the image of laravel-php\n" +
		"Remove what an earlier attempt left\n" +
		"Clone the repo\n" +
		"Check the right to push\n" +
		"Lay the files of the stack\n" +
		"Start the services\n" +
		"Check the services\n" +
		"Remove the project folder\n" +
		"✓ shop is added\n"
	if err != nil || b.out.String() != want {
		t.Errorf("Add = %v and said\n%s\nwant\n%s", err, b.out.String(), want)
	}
}

func TestAddWritesEveryCommandIntoTheLogOfThisAdding(t *testing.T) {
	b := newBench(t)
	b.machine.On(lay, commandtest.Print("Laid into .mosaic/ (project shop).\n"))

	if err := b.flow.Add(t.Context(), shop()); err != nil {
		t.Fatalf("Add = %v", err)
	}

	log, err := os.ReadFile(filepath.Join(b.root, "logs", "20261210-081530-shop-add.log"))
	if err != nil {
		t.Fatalf("the log gives %v", err)
	}
	for _, call := range b.machine.Calls {
		if !strings.Contains(string(log), "\n$ "+call+"\n") {
			t.Errorf("the log lacks the command %q", call)
		}
	}
	if !strings.Contains(string(log), "mosaic lay\nLaid into .mosaic/ (project shop).\n") {
		t.Errorf("the log lacks what mosaic lay printed, it reads\n%s", log)
	}
}

func TestAddBuildsTheImageThatIsMissingAndSaysSo(t *testing.T) {
	b := newBench(t)
	b.machine.On(inspect, commandtest.Fail(1))

	err := b.flow.Add(t.Context(), shop())

	if err != nil {
		t.Fatalf("Add = %v", err)
	}
	if built := b.machine.Calls[3]; !strings.HasPrefix(built, "docker build --tag "+b.image+" ") {
		t.Errorf("the fourth command was %q, want the build of the image %s", built, b.image)
	}
	if said := "Prepare the image of laravel-php\n    The image was missing and is built now.\n"; !strings.Contains(b.out.String(), said) {
		t.Errorf("Add said\n%s\nwant in it\n%s", b.out.String(), said)
	}
}

func TestAddSaysThatARepoIsEmptyAndAddsItTheSame(t *testing.T) {
	b := newBench(t)
	b.machine.On(head, commandtest.Fail(1))

	err := b.flow.Add(t.Context(), shop())

	said := "Clone the repo\n    The repo is empty.\n" +
		"Check the right to push\n    Left out: an empty repo holds nothing to try a push with.\n"
	if err != nil || !strings.Contains(b.out.String(), said) || !b.saved() {
		t.Errorf("Add = %v, saved %v and said\n%s\nwant no error, the project saved and in it\n%s", err, b.saved(), b.out.String(), said)
	}
	for _, call := range b.machine.Calls {
		if strings.HasPrefix(call, push) {
			t.Errorf("the command %q ran, want no push tried on an empty repo", call)
		}
	}
}

func TestAddRefusesASignInThatMayNotPushToTheRepo(t *testing.T) {
	b := newBench(t)
	b.machine.On(push, commandtest.Fail(128))

	err := b.flow.Add(t.Context(), shop())

	if !errors.Is(err, folder.ErrPush) || !strings.HasPrefix(err.Error(), "Check the right to push: ") || b.saved() || !b.gone() {
		t.Errorf("Add = %v, saved %v, the folder gone %v, want the missing right named, nothing saved and the folder gone", err, b.saved(), b.gone())
	}
}

func TestAddEndsAtTheStepThatFailsAndTakesAwayWhatItMade(t *testing.T) {
	cases := []struct {
		name string
		// fails is the start of the command that fails, step is the step the error names.
		fails, step string
		// ran is how many commands of a good adding ran before the removal at the end.
		ran int
	}{
		{"the clone", clone, "Clone the repo", 5},
		{"the look for a commit", head, "Clone the repo", 6},
		{"the try of a push", push, "Check the right to push", 7},
		{"the laying", lay, "Lay the files of the stack", 8},
		{"the start of the services", "docker compose --project-name " + "NAME" + " --project-directory . --env-file .mosaic/.env --file .mosaic/compose.yaml up", "Start the services", 9},
		{"the check of the services", "docker compose --project-name " + "NAME" + " --project-directory . --env-file .mosaic/.env --file .mosaic/compose.yaml exec", "Check the services", 10},
	}
	for _, c := range cases {
		b := newBench(t)
		b.machine.On(strings.Replace(c.fails, "NAME", b.name, 1), commandtest.Fail(42))

		err := b.flow.Add(t.Context(), shop())

		if err == nil || !strings.HasPrefix(err.Error(), c.step+": ") || command.Code(err) != 42 {
			t.Errorf("%s: Add = %v, want the step %q named with the exit code 42", c.name, err, c.step)
		}
		good := b.commands()
		want := slices.Concat(good[:c.ran], good[len(good)-1:])
		if !reflect.DeepEqual(b.machine.Calls, want) {
			t.Errorf("%s: the commands were\n%s\nwant\n%s", c.name, strings.Join(b.machine.Calls, "\n"), strings.Join(want, "\n"))
		}
		if b.saved() || !b.gone() || strings.Contains(b.out.String(), "✓") {
			t.Errorf("%s: saved %v, the folder gone %v, said\n%s\nwant nothing saved, the folder gone and no success said", c.name, b.saved(), b.gone(), b.out.String())
		}
	}
}

func TestAddStartsNothingOnAMachineThatIsNotReady(t *testing.T) {
	cases := []struct {
		name, fails string
		want        error
		ran         int
	}{
		{"Docker does not answer", dockerVersion, image.ErrDocker, 1},
		{"gh is not signed in", signIn, host.ErrSignIn, 2},
		{"the image cannot be built", build, nil, 4},
	}
	for _, c := range cases {
		b := newBench(t)
		b.machine.On(inspect, commandtest.Fail(1))
		b.machine.On(c.fails, commandtest.Fail(1))

		err := b.flow.Add(t.Context(), shop())

		if err == nil || (c.want != nil && !errors.Is(err, c.want)) || len(b.machine.Calls) != c.ran {
			t.Errorf("%s: Add = %v after %d commands, want an error after %d commands: no folder was made, so none is removed", c.name, err, len(b.machine.Calls), c.ran)
		}
		if b.saved() {
			t.Errorf("%s: the project is saved", c.name)
		}
	}
}

func TestAddRemovesTheFolderAlsoWhenItIsStopped(t *testing.T) {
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
	b.machine.On("docker compose --project-name "+b.name+" --project-directory", func(ctx context.Context, _ command.Command) error {
		stop()
		return ctx.Err()
	})

	err := b.flow.Add(ctx, shop())

	if !errors.Is(err, context.Canceled) || b.saved() {
		t.Errorf("Add = %v and saved %v, want the stop handed back and nothing saved", err, b.saved())
	}
	if last := b.machine.Calls[len(b.machine.Calls)-1]; !strings.HasSuffix(last, "down --volumes --remove-orphans") || !alive {
		t.Errorf("the last command was %q, in time left: %v, want the removal with time of its own", last, alive)
	}
}

func TestAddDoesNotSaveAProjectWhoseFolderCouldNotBeRemoved(t *testing.T) {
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

	err := b.flow.Add(t.Context(), shop())

	if err == nil || !strings.HasPrefix(err.Error(), "Remove the project folder: ") || b.saved() {
		t.Errorf("Add = %v and saved %v, want the removal named and nothing saved", err, b.saved())
	}
}

func TestAddRefusesWhatCannotBeAddedBeforeItTouchesAnything(t *testing.T) {
	wrongName, wrongRepo := shop(), shop()
	wrongName.Name = "../shop"
	wrongRepo.Repo = "git@example.com:team/shop.git"
	cases := []struct {
		name    string
		project project.Project
		before  func(*bench)
		want    error
	}{
		{"a name that cannot name a folder", wrongName, nil, project.ErrName},
		{"a repo over SSH", wrongRepo, nil, project.ErrRepo},
		{"a name that is taken", shop(), func(b *bench) { _ = project.Add(b.store, shop()) }, project.ErrExists},
	}
	for _, c := range cases {
		b := newBench(t)
		if c.before != nil {
			c.before(b)
		}

		err := b.flow.Add(t.Context(), c.project)

		_, logs := os.Stat(filepath.Join(b.root, "logs"))
		if !errors.Is(err, c.want) || len(b.machine.Calls) != 0 || b.out.Len() != 0 || !os.IsNotExist(logs) {
			t.Errorf("%s: Add = %v after the commands %q, said %q, logs: %v, want %v and nothing done, said or logged",
				c.name, err, b.machine.Calls, b.out.String(), logs, c.want)
		}
	}
}

func TestAddRefusesAProjectThatIsBeingWorkedOn(t *testing.T) {
	b := newBench(t)
	unlock, err := run.Lock(b.store, "shop")
	if err != nil {
		t.Fatalf("Lock = %v", err)
	}

	busy := b.flow.Add(t.Context(), shop())
	if err := unlock(); err != nil {
		t.Fatalf("unlock = %v", err)
	}
	free := b.flow.Add(t.Context(), shop())

	if !errors.Is(busy, run.ErrBusy) || free != nil {
		t.Errorf("Add = %v while the project is taken and %v once it is free, want %v and no error", busy, free, run.ErrBusy)
	}
}

func TestAddGivesTheProjectFreeAgainAfterAFailure(t *testing.T) {
	b := newBench(t)
	b.machine.On(clone, commandtest.Fail(128))
	if err := b.flow.Add(t.Context(), shop()); err == nil {
		t.Fatal("Add = no error, want the clone to fail")
	}

	unlock, err := run.Lock(b.store, "shop")

	if err != nil {
		t.Fatalf("Lock = %v after a failed adding, want the project free", err)
	}
	if err := unlock(); err != nil {
		t.Errorf("unlock = %v", err)
	}
}
