// Package folder is the project folder of one piece of work: the code from Git, the files of the stack from its
// image, the services in containers. And it takes all of it away again.
//
// Every step is one command of gh, git or docker, the same a developer would type by hand. A step says whether it
// succeeded by the exit code of its command, never by what the command printed.
package folder

import (
	"context"
	"crypto/sha256"
	"fmt"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/agentic-software-engineers/mosaic/internal/command"
	"github.com/agentic-software-engineers/mosaic/internal/fault"
	"github.com/agentic-software-engineers/mosaic/internal/project"
	"github.com/agentic-software-engineers/mosaic/internal/store"
)

// ErrPath is the error for a data folder Docker cannot be given.
var ErrPath = fault.Invalid("the folder Mosaic keeps its files in has no colon in its path")

// ErrSignIn is the error for a host of a repo that gh has no sign-in for.
var ErrSignIn = fault.Unavailable("gh is not signed in to the host of the repo: sign in with gh auth login")

// ErrPush is the error for a sign-in of gh that may not write to the repo.
var ErrPush = fault.Unavailable("the sign-in of gh may not push to the repo: its token needs the right to write the contents")

// ErrHost is the error for a repo address that names no host.
var ErrHost = fault.Invalid("the address of the repo names no host")

// startTimeout is how many seconds the services of a folder get to start.
const startTimeout = "120"

// Folder is the project folder of one piece of work.
type Folder struct {
	// Path is where the folder lies: work/<name> in the store.
	Path    string
	Project project.Project
	// Image is the image of the project's stack.
	Image string
	// Name names the containers, networks and volumes of the folder, so that they meet no others on the machine.
	Name   string
	Runner command.Runner
}

// Open is the project folder of a project. Nothing is made yet.
func Open(s *store.Store, p project.Project, image string, r command.Runner) (Folder, error) {
	path, err := project.WorkDir(s, p.Name)
	if err != nil {
		return Folder{}, err
	}
	// Docker reads a colon in the path of a folder as the border to the path in the container.
	if strings.Contains(path, ":") {
		return Folder{}, fmt.Errorf("%w: %s", ErrPath, path)
	}
	// The same project in the same store always gets the same name, so its containers are found again. The path
	// of the store is part of it: two stores can each hold a project of one name.
	mark := sha256.Sum256([]byte(s.Path() + "\x00" + p.Name))
	return Folder{Path: path, Project: p, Image: image, Name: fmt.Sprintf("mosaic-%x", mark[:6]), Runner: r}, nil
}

// CheckSignIn asks gh whether it is signed in to the host of the repo. Git gets its token from there.
func (f Folder) CheckSignIn(ctx context.Context) error {
	address, err := url.Parse(f.Project.Repo)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrHost, err)
	}
	if address.Hostname() == "" {
		return fmt.Errorf("%w: %s", ErrHost, f.Project.Repo)
	}
	status, err := command.Command{Name: "gh", Args: []string{"auth", "status", "--hostname"}}.
		WithValues(strings.ToLower(address.Hostname()))
	if err != nil {
		return err
	}
	if err := f.Runner.Run(ctx, status); err != nil {
		// A stop of Mosaic is no answer of gh.
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("%w: %w", ErrSignIn, err)
	}
	return nil
}

// git is a command of Git that talks to the host of the repo. Git asks gh for the token, for this one command
// only: nothing is written into the Git settings of the user.
func git(dir string, args ...string) command.Command {
	// The empty helper drops every helper the user has set, so only gh answers.
	token := []string{"-c", "credential.helper=", "-c", "credential.helper=!gh auth git-credential"}
	return command.Command{
		Dir:  dir,
		Name: "git",
		Args: append(token, args...),
		// Without a sign-in Git fails, it never asks in the terminal.
		Set: []string{"GIT_TERMINAL_PROMPT=0"},
	}
}

// Clone fetches the code of the project into the folder.
func (f Folder) Clone(ctx context.Context) error {
	parent := filepath.Dir(f.Path)
	clone, err := git(parent, "clone", "--quiet").WithValues(f.Project.Repo, f.Path)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(parent, 0o750); err != nil {
		return err
	}
	return f.Runner.Run(ctx, clone)
}

// CheckPush asks the host of the repo whether the sign-in of gh may push to it. Git goes through a push that
// transfers nothing: the host answers the question, and the repo stays as it is. It needs a commit in the folder.
func (f Folder) CheckPush(ctx context.Context) error {
	probe := git(f.Path, "push", "--dry-run", "--quiet", "origin", "HEAD:refs/heads/mosaic-probe")
	if err := f.Runner.Run(ctx, probe); err != nil {
		// A stop of Mosaic is no answer of the host.
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("%w: %w", ErrPush, err)
	}
	return nil
}

// HasCommits reports whether the repo in the folder has a commit. A repo without one is empty.
func (f Folder) HasCommits(ctx context.Context) (bool, error) {
	head := command.Command{Dir: f.Path, Name: "git", Args: []string{"rev-parse", "--verify", "--quiet", "HEAD"}}
	err := f.Runner.Run(ctx, head)
	switch command.Code(err) {
	case 0:
		return true, nil
	// Git ends with 1 when the name HEAD stands for no commit.
	case 1:
		return false, nil
	default:
		return false, err
	}
}

// Lay lets the image of the stack put its files into the folder, with the values of the project: its name, the
// image, and every option as MOSAIC_OPTION_<NAME>.
func (f Folder) Lay(ctx context.Context) error {
	args := []string{"run", "--rm", "--volume", f.Path + ":/workspace"}
	values := []string{"MOSAIC_PROJECT=" + f.Project.Name, "MOSAIC_IMAGE=" + f.Image}
	for _, name := range slices.Sorted(maps.Keys(f.Project.Options)) {
		values = append(values, "MOSAIC_OPTION_"+strings.ToUpper(name)+"="+f.Project.Options[name])
	}
	for _, value := range values {
		args = append(args, "--env", value)
	}
	args = append(args, f.Image, "mosaic", "lay")
	return f.Runner.Run(ctx, command.Command{Dir: f.Path, Name: "docker", Args: args})
}

// Start starts the services of the stack and waits until they run. Services the repo brings itself are not
// among them.
func (f Folder) Start(ctx context.Context) error {
	return f.Runner.Run(ctx, f.compose("up", "--detach", "--wait", "--wait-timeout", startTimeout))
}

// Check runs the check of the stack in the app container: it says whether the environment is ready for work.
func (f Folder) Check(ctx context.Context) error {
	return f.Runner.Run(ctx, f.compose("exec", "--no-TTY", "app", "mosaic", "check"))
}

// Remove stops the containers of the folder, drops their data and deletes the folder. It finds the containers by
// their name alone, so it also removes what is left of a folder that is gone already.
func (f Folder) Remove(ctx context.Context) error {
	parent := filepath.Dir(f.Path)
	if err := os.MkdirAll(parent, 0o750); err != nil {
		return err
	}
	// From the folder above, without a file of the project: what the repo holds is not read for this.
	down := command.Command{
		Dir:  parent,
		Name: "docker",
		Args: []string{"compose", "--project-name", f.Name, "down", "--volumes", "--remove-orphans"},
	}
	if err := f.Runner.Run(ctx, down); err != nil {
		return err
	}
	if os.RemoveAll(f.Path) == nil {
		return nil
	}
	// What a container wrote as another user, only a container can delete.
	sweep := command.Command{
		Dir:  parent,
		Name: "docker",
		Args: []string{"run", "--rm", "--volume", parent + ":/work", f.Image, "rm", "-rf", "/work/" + filepath.Base(f.Path)},
	}
	if err := f.Runner.Run(ctx, sweep); err != nil {
		return err
	}
	return os.RemoveAll(f.Path)
}

// compose is a command of Docker Compose for the folder: under the folder's own name, with the values mosaic lay
// wrote, and with the services of the stack only.
func (f Folder) compose(args ...string) command.Command {
	base := []string{
		"compose", "--project-name", f.Name, "--project-directory", ".",
		"--env-file", ".mosaic/.env", "--file", ".mosaic/compose.yaml",
	}
	return command.Command{Dir: f.Path, Name: "docker", Args: append(base, args...)}
}
