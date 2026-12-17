package folder_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agentic-software-engineers/mosaic/internal/command"
	"github.com/agentic-software-engineers/mosaic/internal/folder"
	"github.com/agentic-software-engineers/mosaic/internal/image"
	"github.com/agentic-software-engineers/mosaic/internal/project"
	"github.com/agentic-software-engineers/mosaic/internal/store"
)

// The tests of this file run the real git and the real Docker: they build the image of the stack laravel-php
// from the files in the program and start its services. They run only where MOSAIC_TEST_DOCKER is set.

// realMachine is the real machine with a log of everything it ran. A test that fails prints the log.
func realMachine(t *testing.T) command.Runner {
	t.Helper()
	if os.Getenv("MOSAIC_TEST_DOCKER") == "" {
		t.Skip("MOSAIC_TEST_DOCKER is not set: no test with the real Docker")
	}
	var log bytes.Buffer
	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("what the machine ran:\n%s", log.String())
		}
	})
	return command.Logged(command.System{}, &log)
}

// repo makes a Git repo in a folder of its own and returns its path, which Git clones like an address. With a
// file it gets a first commit that holds the file.
func repo(t *testing.T, r command.Runner, file string) string {
	t.Helper()
	dir := t.TempDir()
	steps := [][]string{{"init", "--quiet", "--initial-branch=main"}}
	if file != "" {
		if err := os.WriteFile(filepath.Join(dir, file), []byte("# Shop\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		steps = append(steps,
			[]string{"add", "--all"},
			[]string{"-c", "user.name=Mosaic", "-c", "user.email=mosaic@example.com", "commit", "--quiet", "--message", "chore: start"},
		)
	}
	for _, args := range steps {
		if err := r.Run(t.Context(), command.Command{Dir: dir, Name: "git", Args: args}); err != nil {
			t.Fatalf("git %v = %v", args, err)
		}
	}
	return dir
}

// opened is the folder of a project with the given repo in a new store, with the image of its stack built. The
// test removes the folder at its end, whatever happened.
func opened(t *testing.T, r command.Runner, address string) folder.Folder {
	t.Helper()
	built, _, err := image.Ensure(t.Context(), r, "laravel-php")
	if err != nil {
		t.Fatalf("image.Ensure = %v", err)
	}
	p := project.Project{Name: "shop", Repo: address, Host: "github", Stack: "laravel-php", Agent: "claude", Options: map[string]string{"kit": "react"}}
	f, err := folder.Open(store.Open(t.TempDir()), p, built, r)
	if err != nil {
		t.Fatalf("Open = %v", err)
	}
	t.Cleanup(func() {
		// The context of the test has ended by now.
		if err := f.Remove(context.Background()); err != nil {
			t.Errorf("Remove at the end of the test = %v", err)
		}
	})
	return f
}

// containers counts the containers of a folder, running or not.
func containers(t *testing.T, f folder.Folder) int {
	t.Helper()
	list := command.Command{Name: "docker", Args: []string{"ps", "--all", "--quiet", "--filter", "label=com.docker.compose.project=" + f.Name}}
	out, err := command.Output(t.Context(), command.System{}, list)
	if err != nil {
		t.Fatalf("docker ps = %v", err)
	}
	return len(strings.Fields(out))
}

func TestWithDockerAFolderGoesFromTheCloneToRunningServicesAndAway(t *testing.T) {
	r := realMachine(t)
	f := opened(t, r, repo(t, r, "README.md"))

	if err := f.Clone(t.Context()); err != nil {
		t.Fatalf("Clone = %v", err)
	}
	if has, err := f.HasCommits(t.Context()); err != nil || !has {
		t.Fatalf("HasCommits = %v, %v, want the commit of the repo found", has, err)
	}
	// The try of a push goes well and leaves nothing in the repo it asks.
	if err := f.CheckPush(t.Context()); err != nil {
		t.Errorf("CheckPush = %v", err)
	}
	branches := command.Command{Dir: f.Project.Repo, Name: "git", Args: []string{"branch", "--list", "mosaic-probe"}}
	if out, err := command.Output(t.Context(), command.System{}, branches); err != nil || out != "" {
		t.Errorf("the repo has the branch %q, %v, want no branch made by the try", out, err)
	}
	if err := f.Lay(t.Context()); err != nil {
		t.Fatalf("Lay = %v", err)
	}
	values, err := os.ReadFile(filepath.Join(f.Path, ".mosaic", ".env"))
	want := "MOSAIC_PROJECT=shop\nMOSAIC_IMAGE=" + f.Image + "\nMOSAIC_OPTION_KIT=react\n"
	if err != nil || string(values) != want {
		t.Errorf(".mosaic/.env reads %q, %v, want %q", values, err, want)
	}
	if info, err := os.Stat(filepath.Join(f.Path, ".mosaic", "compose.yaml")); err != nil || info.Size() == 0 {
		t.Errorf(".mosaic/compose.yaml gives %v, want the file of the stack", err)
	}
	// Git sees nothing of what was laid.
	status := command.Command{Dir: f.Path, Name: "git", Args: []string{"status", "--porcelain"}}
	if out, err := command.Output(t.Context(), command.System{}, status); err != nil || out != "" {
		t.Errorf("git status = %q, %v, want a clean folder", out, err)
	}
	if err := f.Start(t.Context()); err != nil {
		t.Fatalf("Start = %v", err)
	}
	if err := f.Check(t.Context()); err != nil {
		t.Errorf("Check = %v", err)
	}
	if count := containers(t, f); count != 1 {
		t.Errorf("the folder has %d containers, want the one of the app", count)
	}

	if err := f.Remove(t.Context()); err != nil {
		t.Fatalf("Remove = %v", err)
	}

	if _, err := os.Stat(f.Path); !os.IsNotExist(err) || containers(t, f) != 0 {
		t.Errorf("after Remove the folder gives %v and has %d containers, want both gone", err, containers(t, f))
	}
}

func TestWithDockerAnEmptyRepoIsSeenAsEmptyAndOpensTheSame(t *testing.T) {
	r := realMachine(t)
	f := opened(t, r, repo(t, r, ""))

	if err := f.Clone(t.Context()); err != nil {
		t.Fatalf("Clone = %v", err)
	}
	has, err := f.HasCommits(t.Context())
	if err != nil || has {
		t.Fatalf("HasCommits = %v, %v, want no commit in an empty repo", has, err)
	}
	if err := f.Lay(t.Context()); err != nil {
		t.Fatalf("Lay = %v", err)
	}
	if err := f.Start(t.Context()); err != nil {
		t.Fatalf("Start = %v", err)
	}
	if err := f.Check(t.Context()); err != nil {
		t.Errorf("Check = %v", err)
	}
}

func TestWithDockerRemoveFindsContainersWhoseFolderIsGone(t *testing.T) {
	r := realMachine(t)
	f := opened(t, r, repo(t, r, "README.md"))
	for name, step := range map[string]func(context.Context) error{"Clone": f.Clone, "Lay": f.Lay} {
		if err := step(t.Context()); err != nil {
			t.Fatalf("%s = %v", name, err)
		}
	}
	if err := f.Start(t.Context()); err != nil {
		t.Fatalf("Start = %v", err)
	}
	// As after a crash: the folder is deleted by hand, the container still runs.
	if err := os.RemoveAll(f.Path); err != nil {
		t.Fatal(err)
	}

	if err := f.Remove(t.Context()); err != nil {
		t.Fatalf("Remove = %v", err)
	}

	if count := containers(t, f); count != 0 {
		t.Errorf("the folder has %d containers after Remove, want none", count)
	}
}

func TestWithDockerTheCheckFailsInAFolderNothingWasLaidInto(t *testing.T) {
	r := realMachine(t)
	f := opened(t, r, repo(t, r, "README.md"))
	if err := f.Clone(t.Context()); err != nil {
		t.Fatalf("Clone = %v", err)
	}
	if err := f.Lay(t.Context()); err != nil {
		t.Fatalf("Lay = %v", err)
	}
	if err := f.Start(t.Context()); err != nil {
		t.Fatalf("Start = %v", err)
	}
	// The app container sees the folder: without the laid file the check of the stack must fail.
	if err := os.Remove(filepath.Join(f.Path, ".mosaic", "compose.yaml")); err != nil {
		t.Fatal(err)
	}

	err := f.Check(t.Context())

	if command.Code(err) != 1 {
		t.Errorf("Check = %v, want the exit code 1 of the check of the stack", err)
	}
}
