package folder_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"testing"

	"github.com/agentic-software-engineers/mosaic/internal/command"
	"github.com/agentic-software-engineers/mosaic/internal/commandtest"
	"github.com/agentic-software-engineers/mosaic/internal/fault"
	"github.com/agentic-software-engineers/mosaic/internal/folder"
	"github.com/agentic-software-engineers/mosaic/internal/host"
	"github.com/agentic-software-engineers/mosaic/internal/project"
	"github.com/agentic-software-engineers/mosaic/internal/store"
)

// stackImage is the image the folders of the tests run with.
const stackImage = "mosaic-laravel-php:0123456789ab"

// shop is the project the folders of the tests belong to.
func shop() project.Project {
	return project.Project{
		Name:    "shop",
		Repo:    "https://example.com/team/shop.git",
		Host:    "github",
		Stack:   "laravel-php",
		Options: map[string]string{"kit": "react", "database": "postgres"},
	}
}

// open is the folder of the project shop in a new store, with a stand-in for the programs of the machine.
func open(t *testing.T) (folder.Folder, *commandtest.Fake, string) {
	t.Helper()
	root := t.TempDir()
	machine := &commandtest.Fake{}
	f, err := folder.Open(store.Open(root), shop(), stackImage, machine)
	if err != nil {
		t.Fatalf("Open = %v", err)
	}
	return f, machine, root
}

// only fails the test unless the machine ran exactly the given command, and hands the command back in full.
func only(t *testing.T, machine *commandtest.Fake, want string) command.Command {
	t.Helper()
	if !reflect.DeepEqual(machine.Calls, []string{want}) {
		t.Fatalf("the commands were %q, want only %q", machine.Calls, want)
	}
	return machine.Commands[0]
}

func TestOpenPutsTheFolderIntoTheStoreAndNamesItsContainers(t *testing.T) {
	f, _, root := open(t)

	if want := filepath.Join(root, "work", "shop"); f.Path != want {
		t.Errorf("Path = %q, want %q", f.Path, want)
	}
	if !regexp.MustCompile(`^mosaic-[0-9a-f]{12}$`).MatchString(f.Name) {
		t.Errorf("Name = %q, want mosaic- with twelve characters of 0-9 and a-f", f.Name)
	}
	if _, err := os.Stat(filepath.Join(root, "work")); !os.IsNotExist(err) {
		t.Errorf("the folder work gives %v, want nothing made by opening", err)
	}
}

func TestOpenGivesTheSameNameForTheSameProjectInTheSameStoreOnly(t *testing.T) {
	root, machine := t.TempDir(), &commandtest.Fake{}
	blog := shop()
	blog.Name = "blog"

	first, err1 := folder.Open(store.Open(root), shop(), stackImage, machine)
	again, err2 := folder.Open(store.Open(root), shop(), stackImage, machine)
	other, err3 := folder.Open(store.Open(root), blog, stackImage, machine)
	elsewhere, err4 := folder.Open(store.Open(t.TempDir()), shop(), stackImage, machine)

	if err := errors.Join(err1, err2, err3, err4); err != nil {
		t.Fatalf("Open = %v", err)
	}
	if first.Name != again.Name || first.Name == other.Name || first.Name == elsewhere.Name {
		t.Errorf("the names are %q, %q again, %q for another project and %q in another store, want the first two the same and the others different",
			first.Name, again.Name, other.Name, elsewhere.Name)
	}
}

func TestOpenRefusesAProjectAndAStoreItCannotWorkWith(t *testing.T) {
	machine := &commandtest.Fake{}
	unnamed := shop()
	unnamed.Name = "../shop"

	_, name := folder.Open(store.Open(t.TempDir()), unnamed, stackImage, machine)
	// Docker reads a colon in the path of a folder as the border to the path in the container.
	_, colon := folder.Open(store.Open(filepath.Join(t.TempDir(), "a:b")), shop(), stackImage, machine)

	if !errors.Is(name, project.ErrName) || !errors.Is(colon, folder.ErrPath) {
		t.Errorf("Open = %v and %v, want %v and %v", name, colon, project.ErrName, folder.ErrPath)
	}
}

func TestCheckSignInAsksGhForTheHostOfTheRepo(t *testing.T) {
	f, machine, _ := open(t)

	err := f.CheckSignIn(t.Context())

	if err != nil {
		t.Fatalf("CheckSignIn = %v", err)
	}
	only(t, machine, "gh auth status --hostname example.com")
}

func TestCheckSignInTakesTheHostWithoutPortAndUser(t *testing.T) {
	f, machine, _ := open(t)
	f.Project.Repo = "https://git:secret@Code.Example.com:8443/team/shop.git"

	err := f.CheckSignIn(t.Context())

	if err != nil {
		t.Fatalf("CheckSignIn = %v", err)
	}
	only(t, machine, "gh auth status --hostname code.example.com")
}

func TestCheckSignInNamesAHostGhIsNotSignedInTo(t *testing.T) {
	answers := map[string]commandtest.Answer{
		"no sign-in for the host": commandtest.Fail(1),
		"gh is not installed":     func(context.Context, command.Command) error { return os.ErrNotExist },
	}
	for name, answer := range answers {
		f, machine, _ := open(t)
		machine.On("gh auth status", answer)

		err := f.CheckSignIn(t.Context())

		if !errors.Is(err, host.ErrSignIn) || !errors.Is(err, fault.ErrUnavailable) {
			t.Errorf("%s: CheckSignIn = %v, want %v, of the kind %v", name, err, host.ErrSignIn, fault.ErrUnavailable)
		}
	}
}

func TestCheckSignInRefusesAnAddressWithoutAHost(t *testing.T) {
	for _, repo := range []string{"https:///team/shop.git", "https://-oProxyCommand=x/team/shop.git", "https://exa mple.com/x"} {
		f, machine, _ := open(t)
		f.Project.Repo = repo

		err := f.CheckSignIn(t.Context())

		if err == nil || len(machine.Calls) != 0 {
			t.Errorf("repo %q: CheckSignIn = %v after the commands %q, want an error and no command", repo, err, machine.Calls)
		}
	}
}

func TestCloneFetchesTheRepoWithTheTokenOfGh(t *testing.T) {
	f, machine, root := open(t)

	err := f.Clone(t.Context())

	if err != nil {
		t.Fatalf("Clone = %v", err)
	}
	clone := only(t, machine, "git -c credential.helper= -c credential.helper=!gh auth git-credential clone --quiet "+
		"https://example.com/team/shop.git "+f.Path)
	if want := filepath.Join(root, "work"); clone.Dir != want {
		t.Errorf("git ran in %q, want %q", clone.Dir, want)
	}
	if info, err := os.Stat(clone.Dir); err != nil || !info.IsDir() {
		t.Errorf("the folder git ran in gives %v, want it made before the clone", err)
	}
	// Without a sign-in Git fails, it never asks in the terminal.
	if want := []string{"GIT_TERMINAL_PROMPT=0"}; !reflect.DeepEqual(clone.Set, want) {
		t.Errorf("git got the variables %q, want %q", clone.Set, want)
	}
}

func TestCloneHandsBackTheFailureOfGit(t *testing.T) {
	f, machine, _ := open(t)
	machine.On("git", commandtest.Fail(128))

	err := f.Clone(t.Context())

	if command.Code(err) != 128 {
		t.Errorf("Clone = %v, want the exit code 128 of git", err)
	}
}

func TestCloneRefusesARepoGitWouldReadAsASwitch(t *testing.T) {
	f, machine, _ := open(t)
	f.Project.Repo = "--upload-pack=x"

	err := f.Clone(t.Context())

	if !errors.Is(err, command.ErrUnsafeValue) || len(machine.Calls) != 0 {
		t.Errorf("Clone = %v after the commands %q, want %v and no command", err, machine.Calls, command.ErrUnsafeValue)
	}
}

func TestHasCommitsReadsTheExitCodeOfGit(t *testing.T) {
	cases := []struct {
		name   string
		answer commandtest.Answer
		want   bool
		failed bool
	}{
		{"a commit", nil, true, false},
		{"no commit, the repo is empty", commandtest.Fail(1), false, false},
		{"no repo in the folder", commandtest.Fail(128), false, true},
		{"git is not installed", func(context.Context, command.Command) error { return os.ErrNotExist }, false, true},
	}
	for _, c := range cases {
		f, machine, _ := open(t)
		machine.On("git rev-parse", c.answer)

		got, err := f.HasCommits(t.Context())

		if got != c.want || (err != nil) != c.failed {
			t.Errorf("%s: HasCommits = %v, %v, want %v and an error: %v", c.name, got, err, c.want, c.failed)
		}
		if asked := only(t, machine, "git rev-parse --verify --quiet HEAD"); asked.Dir != f.Path {
			t.Errorf("%s: git ran in %q, want the folder %q", c.name, asked.Dir, f.Path)
		}
	}
}

func TestLayRunsTheScriptOfTheStackWithTheValuesOfTheProject(t *testing.T) {
	f, machine, _ := open(t)

	err := f.Lay(t.Context())

	if err != nil {
		t.Fatalf("Lay = %v", err)
	}
	// The options come in the order of their names, each as MOSAIC_OPTION_ with its name in capitals.
	only(t, machine, "docker run --rm --volume "+f.Path+":/workspace"+
		" --env MOSAIC_PROJECT=shop --env MOSAIC_IMAGE="+stackImage+
		" --env MOSAIC_OPTION_DATABASE=postgres --env MOSAIC_OPTION_KIT=react "+
		stackImage+" mosaic lay")
}

func TestLayOfAProjectWithoutOptionsNamesNone(t *testing.T) {
	f, machine, _ := open(t)
	f.Project.Options = nil

	err := f.Lay(t.Context())

	if err != nil {
		t.Fatalf("Lay = %v", err)
	}
	only(t, machine, "docker run --rm --volume "+f.Path+":/workspace --env MOSAIC_PROJECT=shop --env MOSAIC_IMAGE="+stackImage+" "+stackImage+" mosaic lay")
}

// compose is how every command of Docker Compose for a folder starts: its own name for the containers, and only
// the services of the stack.
func compose(f folder.Folder) string {
	return "docker compose --project-name " + f.Name + " --project-directory . --env-file .mosaic/.env --file .mosaic/compose.yaml"
}

func TestStartStartsTheServicesOfTheStackAndWaitsForThem(t *testing.T) {
	f, machine, _ := open(t)

	err := f.Start(t.Context())

	if err != nil {
		t.Fatalf("Start = %v", err)
	}
	if up := only(t, machine, compose(f)+" up --detach --wait --wait-timeout 120"); up.Dir != f.Path {
		t.Errorf("docker ran in %q, want the folder %q", up.Dir, f.Path)
	}
}

func TestCheckRunsTheCheckOfTheStackInTheAppContainer(t *testing.T) {
	f, machine, _ := open(t)

	err := f.Check(t.Context())

	if err != nil {
		t.Fatalf("Check = %v", err)
	}
	if check := only(t, machine, compose(f)+" exec --no-TTY app mosaic check"); check.Dir != f.Path {
		t.Errorf("docker ran in %q, want the folder %q", check.Dir, f.Path)
	}
}

func TestLayStartAndCheckHandBackTheFailureOfDocker(t *testing.T) {
	steps := map[string]func(folder.Folder) error{
		"Lay":   func(f folder.Folder) error { return f.Lay(t.Context()) },
		"Start": func(f folder.Folder) error { return f.Start(t.Context()) },
		"Check": func(f folder.Folder) error { return f.Check(t.Context()) },
	}
	for name, step := range steps {
		f, machine, _ := open(t)
		machine.On("docker", commandtest.Fail(9))

		if err := step(f); command.Code(err) != 9 {
			t.Errorf("%s = %v, want the exit code 9 of docker", name, err)
		}
	}
}

func TestRemoveTakesTheContainersAndTheFolderAway(t *testing.T) {
	f, machine, root := open(t)
	if err := os.MkdirAll(filepath.Join(f.Path, ".mosaic"), 0o750); err != nil {
		t.Fatal(err)
	}

	err := f.Remove(t.Context())

	if err != nil {
		t.Fatalf("Remove = %v", err)
	}
	// By the name alone, from the folder above: no file of the project is read for it.
	down := only(t, machine, "docker compose --project-name "+f.Name+" down --volumes --remove-orphans")
	if want := filepath.Join(root, "work"); down.Dir != want {
		t.Errorf("docker ran in %q, want %q", down.Dir, want)
	}
	if _, err := os.Stat(f.Path); !os.IsNotExist(err) {
		t.Errorf("the folder gives %v, want it removed", err)
	}
}

func TestRemoveTakesContainersAwayWhoseFolderIsGone(t *testing.T) {
	f, machine, _ := open(t)

	err := f.Remove(t.Context())

	if err != nil {
		t.Fatalf("Remove = %v", err)
	}
	only(t, machine, "docker compose --project-name "+f.Name+" down --volumes --remove-orphans")
}

func TestRemoveKeepsTheFolderWhenTheContainersCannotBeStopped(t *testing.T) {
	f, machine, _ := open(t)
	if err := os.MkdirAll(f.Path, 0o750); err != nil {
		t.Fatal(err)
	}
	machine.On("docker compose", commandtest.Fail(1))

	err := f.Remove(t.Context())

	if _, stat := os.Stat(f.Path); command.Code(err) != 1 || stat != nil {
		t.Errorf("Remove = %v and the folder gives %v, want the exit code 1 and the folder still there", err, stat)
	}
}

// The rights of a folder nothing can be deleted in, and of one its owner can delete in.
const (
	readOnly os.FileMode = 0o500
	writable os.FileMode = 0o700
)

// locked puts a file into the folder that the user of the test cannot delete, as a container leaves it that
// wrote with another user. The test puts the rights back at its end.
func locked(t *testing.T, f folder.Folder) string {
	t.Helper()
	inner := filepath.Join(f.Path, "vendor")
	if err := os.MkdirAll(inner, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(inner, "autoload.php"), []byte("<?php"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(inner, readOnly); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(inner, writable) })
	return inner
}

func TestRemoveLetsAContainerDeleteWhatAContainerWrote(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root deletes every file itself")
	}
	f, machine, root := open(t)
	inner := locked(t, f)
	machine.On("docker run", func(context.Context, command.Command) error {
		if err := os.Chmod(inner, writable); err != nil {
			return err
		}
		return os.RemoveAll(f.Path)
	})

	err := f.Remove(t.Context())

	if err != nil {
		t.Fatalf("Remove = %v", err)
	}
	work := filepath.Join(root, "work")
	want := []string{
		"docker compose --project-name " + f.Name + " down --volumes --remove-orphans",
		"docker run --rm --volume " + work + ":/work " + stackImage + " rm -rf /work/shop",
	}
	if !reflect.DeepEqual(machine.Calls, want) {
		t.Errorf("the commands were %q, want %q", machine.Calls, want)
	}
	if _, err := os.Stat(f.Path); !os.IsNotExist(err) {
		t.Errorf("the folder gives %v, want it removed", err)
	}
}

func TestRemoveSaysWhenTheFolderCannotBeDeleted(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root deletes every file itself")
	}
	f, _, _ := open(t)
	locked(t, f)

	err := f.Remove(t.Context())

	if _, stat := os.Stat(f.Path); err == nil || stat != nil {
		t.Errorf("Remove = %v and the folder gives %v, want an error and the folder still there", err, stat)
	}
}

func TestCheckSignInHandsBackAStopAsAStop(t *testing.T) {
	f, machine, _ := open(t)
	ctx, stop := context.WithCancel(t.Context())
	machine.On("gh auth status", func(ctx context.Context, _ command.Command) error {
		stop()
		return ctx.Err()
	})

	err := f.CheckSignIn(ctx)

	if !errors.Is(err, context.Canceled) || errors.Is(err, host.ErrSignIn) {
		t.Errorf("CheckSignIn = %v, want the stop and no word about a missing sign-in", err)
	}
}

func TestCheckPushAsksGitForAPushThatTransfersNothing(t *testing.T) {
	f, machine, _ := open(t)

	err := f.CheckPush(t.Context())

	if err != nil {
		t.Fatalf("CheckPush = %v", err)
	}
	push := only(t, machine, "git -c credential.helper= -c credential.helper=!gh auth git-credential push --dry-run --quiet "+
		"origin HEAD:refs/heads/mosaic-probe")
	if push.Dir != f.Path || !reflect.DeepEqual(push.Set, []string{"GIT_TERMINAL_PROMPT=0"}) {
		t.Errorf("git ran in %q with the variables %q, want the folder %q and no question in the terminal", push.Dir, push.Set, f.Path)
	}
}

func TestCheckPushNamesASignInThatMayNotWrite(t *testing.T) {
	f, machine, _ := open(t)
	machine.On("git", commandtest.Fail(128))

	err := f.CheckPush(t.Context())

	if !errors.Is(err, folder.ErrPush) || !errors.Is(err, fault.ErrUnavailable) || command.Code(err) != 128 {
		t.Errorf("CheckPush = %v, want %v, of the kind %v, with the exit code 128 of git", err, folder.ErrPush, fault.ErrUnavailable)
	}
}

func TestCheckPushHandsBackAStopAsAStop(t *testing.T) {
	f, machine, _ := open(t)
	ctx, stop := context.WithCancel(t.Context())
	machine.On("git", func(ctx context.Context, _ command.Command) error {
		stop()
		return ctx.Err()
	})

	err := f.CheckPush(ctx)

	if !errors.Is(err, context.Canceled) || errors.Is(err, folder.ErrPush) {
		t.Errorf("CheckPush = %v, want the stop and no word about a missing right", err)
	}
}
