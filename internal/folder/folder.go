// Package folder is the project folder of one piece of work: the code from Git, the files of the stack beside
// it, the services in containers. And it takes all of it away again.
//
// No folder of the machine is mounted into a container. The code goes into the app container as a bundle of Git,
// one file that holds commits and nothing else, and the commits of the agent come back the same way.
//
//	work/<name>/repo/                 the code of the project, as Git cloned it: no container sees it
//	work/<name>/stack/compose.yaml    the services of the stack
//	work/<name>/stack/.env            the image they start from and the name for the commits of the agent
//
// Every step is one command of git, docker or the program of the Git host, the same a developer would type by
// hand. A step says whether it succeeded by the exit code of its command, never by what the command printed.
package folder

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/agentic-software-engineers/mosaic/internal/command"
	"github.com/agentic-software-engineers/mosaic/internal/fault"
	"github.com/agentic-software-engineers/mosaic/internal/host"
	"github.com/agentic-software-engineers/mosaic/internal/issue"
	"github.com/agentic-software-engineers/mosaic/internal/project"
	"github.com/agentic-software-engineers/mosaic/internal/stack"
	"github.com/agentic-software-engineers/mosaic/internal/store"
)

// ErrPath is the error for a data folder Docker cannot be given.
var ErrPath = fault.Invalid("the folder Mosaic keeps its files in has no colon in its path")

// ErrEmpty is the error for a repo without a commit: it has no state a branch could start from.
var ErrEmpty = fault.Unavailable("the repo is empty: it needs a first commit before an issue can be built")

// startTimeout is how many seconds the services of a folder get to start.
const startTimeout = "120"

// The folders in a project folder, and the files Mosaic writes for the stack.
const (
	repoDir     = "repo"
	stackDir    = "stack"
	composeFile = "compose.yaml"
	valuesFile  = ".env"
	// inBundle is the bundle that carries the code into the app container, outBundle the one that carries the
	// commits of the agent out of it.
	inBundle  = "in.bundle"
	outBundle = "out.bundle"
)

// ErrCommit is the error for a state of the repo that is no commit.
var ErrCommit = fault.Unavailable("Git did not name the commit the repo stands at")

// commit is the name of a commit as Git prints it.
var commit = regexp.MustCompile(`^[0-9a-f]{40,64}$`)

// handed is the folder in the app container that takes what the program hands in. It lies in the memory.
const handed = "/tmp/mosaic"

// Documents is the folder in the app container that takes the documents of an issue.
const Documents = handed + "/input"

// TrustVariable names the variable that holds a file of certificates a program trusts on top of its own. A
// machine behind a proxy that reads encrypted connections sets it, and the agent in the container needs the same
// file to reach its model.
const TrustVariable = "NODE_EXTRA_CA_CERTS"

// trustFile is the name of that file in the app container.
const trustFile = "ca.crt"

// Folder is the project folder of one piece of work.
type Folder struct {
	// Path is where the folder lies: work/<name> in the store.
	Path    string
	Project project.Project
	// Host is the kind of Git host the repo of the project lies at.
	Host host.Host
	// Image is the image of the project's stack.
	Image string
	// Author is whom the commits of the agent are written for: the account of the sign-in at the Git host.
	Author host.Account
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
	at, err := host.Of(p.Host)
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
	return Folder{Path: path, Project: p, Host: at, Image: image, Name: fmt.Sprintf("mosaic-%x", mark[:6]), Runner: r}, nil
}

// Repo is where the code of the project lies. Mosaic writes none of its own files into it.
func (f Folder) Repo() string {
	return filepath.Join(f.Path, repoDir)
}

// Clone fetches the code of the project into the folder.
func (f Folder) Clone(ctx context.Context) error {
	clone, err := f.Host.Git(f.Path, "clone", "--quiet").WithValues(f.Project.Repo, f.Repo())
	if err != nil {
		return err
	}
	if err := os.MkdirAll(f.Path, 0o750); err != nil {
		return err
	}
	return f.Runner.Run(ctx, clone)
}

// HasCommits reports whether the repo in the folder has a commit. A repo without one is empty.
func (f Folder) HasCommits(ctx context.Context) (bool, error) {
	head := command.Command{Dir: f.Repo(), Name: "git", Args: []string{"rev-parse", "--verify", "--quiet", "HEAD"}}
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

// Switch puts the code on the branch of an issue: the branch of that name the repo has at its host, else a new
// one from where the clone stands. It reports whether it made the branch.
func (f Folder) Switch(ctx context.Context, branch string) (made bool, err error) {
	if err := issue.CheckBranch(branch); err != nil {
		return false, err
	}
	known := command.Command{Dir: f.Repo(), Name: "git", Args: []string{"rev-parse", "--verify", "--quiet", "refs/remotes/origin/" + branch}}
	args := []string{"switch", "--quiet"}
	switch err := f.Runner.Run(ctx, known); command.Code(err) {
	case 0:
	// Git ends with 1 when the repo has no branch of this name.
	case 1:
		made = true
		args = append(args, "--create")
	default:
		return false, err
	}
	return made, f.Runner.Run(ctx, command.Command{Dir: f.Repo(), Name: "git", Args: append(args, branch)})
}

// AskAuthor asks the Git host of the repo whom its sign-in belongs to, and keeps the answer as the author of the
// commits of the agent. That account pushes the commits later, so author and pusher are always the same.
func (f *Folder) AskAuthor(ctx context.Context) error {
	address, err := url.Parse(f.Project.Repo)
	if err != nil {
		return err
	}
	f.Author, err = f.Host.Account(ctx, f.Runner, address.Hostname())
	return err
}

// Start writes the files of the stack beside the code, starts the services of the stack and waits until they
// run. Services the repo brings itself are not among them.
func (f Folder) Start(ctx context.Context) error {
	if err := f.writeStack(); err != nil {
		return err
	}
	return f.Runner.Run(ctx, f.compose("up", "--detach", "--wait", "--wait-timeout", startTimeout))
}

// writeStack writes the services of the stack and the values they need from Mosaic: the image and the author of
// the commits. The name stands in single quotes, which keep a space in it; the host block lets no name through
// that holds a quote.
func (f Folder) writeStack() error {
	files, err := stack.Files(f.Project.Stack)
	if err != nil {
		return err
	}
	services, err := fs.ReadFile(files, composeFile)
	if err != nil {
		return err
	}
	dir := filepath.Join(f.Path, stackDir)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, composeFile), services, 0o600); err != nil {
		return err
	}
	values := fmt.Sprintf("MOSAIC_IMAGE=%s\nMOSAIC_AUTHOR_NAME='%s'\nMOSAIC_AUTHOR_EMAIL=%s\n", f.Image, f.Author.Name, f.Author.Email)
	return os.WriteFile(filepath.Join(dir, valuesFile), []byte(values), 0o600)
}

// HandIn brings the code into the app container, on the branch of the issue. Git packs the branch into a bundle,
// the bundle goes into the container, and Git in the container clones from it into /workspace: so the code there
// belongs to the user of the container.
func (f Folder) HandIn(ctx context.Context, branch string) error {
	if err := issue.CheckBranch(branch); err != nil {
		return err
	}
	bundle := filepath.Join(f.Path, stackDir, inBundle)
	pack := command.Command{Dir: f.Repo(), Name: "git", Args: []string{"bundle", "create", "--quiet", bundle, branch}}
	if err := f.Runner.Run(ctx, pack); err != nil {
		return err
	}
	if err := f.putFile(ctx, inBundle, bundle); err != nil {
		return err
	}
	// The bundle is deleted once it is cloned: it lies in the memory of the container.
	clone := `git clone --quiet --branch "$1" ` + handed + "/" + inBundle + ` /workspace && rm ` + handed + "/" + inBundle
	return f.Runner.Run(ctx, f.exec("sh", "-c", clone, "sh", branch))
}

// HandInDocuments brings the documents of an issue into the app container: the files of the given names from the
// given folder of the machine.
func (f Folder) HandInDocuments(ctx context.Context, dir string, names []string) error {
	for _, name := range names {
		if err := f.putFile(ctx, "input/"+name, filepath.Join(dir, name)); err != nil {
			return err
		}
	}
	return nil
}

// Work is what the coding agent is started with.
type Work struct {
	// Command starts the agent in the app container, in the folder of the code.
	Command []string
	// Task is what the agent reads as its input.
	Task string
	// Trust is a file of certificates on the machine that the agent is to trust as well. Empty means none.
	Trust string
}

// Work lets the coding agent work in the app container until it ends. What the agent prints is its report: the
// exit code alone says whether it ended well.
func (f Folder) Work(ctx context.Context, w Work) error {
	args := []string{"exec", "--no-TTY"}
	if w.Trust != "" {
		if err := f.putFile(ctx, trustFile, w.Trust); err != nil {
			return err
		}
		args = append(args, "--env", TrustVariable+"="+handed+"/"+trustFile)
	}
	start := f.compose(append(append(args, "app"), w.Command...)...)
	start.In = strings.NewReader(w.Task)
	return f.Runner.Run(ctx, start)
}

// putFile writes a file of the machine into the app container, under the given name.
func (f Folder) putFile(ctx context.Context, name, path string) (err error) {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	return f.put(ctx, name, file)
}

// put writes a file into the app container: what the reader holds, under the given name in the folder for what is
// handed in. The path is given to the shell as a value, never as a part of its script.
func (f Folder) put(ctx context.Context, name string, content io.Reader) error {
	write := f.exec("sh", "-c", `mkdir -p "$(dirname "$1")" && cat > "$1"`, "sh", handed+"/"+name)
	write.In = content
	return f.Runner.Run(ctx, write)
}

// exec is a command that runs in the app container, as the user of the image.
func (f Folder) exec(args ...string) command.Command {
	return f.compose(append([]string{"exec", "--no-TTY", "app"}, args...)...)
}

// FetchCommits brings the commits of the agent out of the app container and onto the branch in the repo. Git in
// the container packs what the branch gained since the code was handed in, the bundle comes out as one file, and
// Git in the repo takes the commits from it. A bundle holds commits only: no setting and no hook of the container
// reaches the repo. A branch the agent rewrote instead of adding to is refused.
func (f Folder) FetchCommits(ctx context.Context, branch string) (err error) {
	if err := issue.CheckBranch(branch); err != nil {
		return err
	}
	// The repo was not touched since the code was handed in: it stands where the agent started.
	start, err := command.Output(ctx, f.Runner, command.Command{Dir: f.Repo(), Name: "git", Args: []string{"rev-parse", "--verify", "HEAD"}})
	if err != nil {
		return err
	}
	if !commit.MatchString(start) {
		return ErrCommit
	}
	inside := handed + "/" + outBundle
	if err := f.Runner.Run(ctx, f.exec("git", "bundle", "create", "--quiet", inside, start+".."+branch)); err != nil {
		return err
	}
	bundle := filepath.Join(f.Path, stackDir, outBundle)
	file, err := os.OpenFile(bundle, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	read := f.exec("cat", inside)
	read.Out = file
	if err := errors.Join(f.Runner.Run(ctx, read), file.Close()); err != nil {
		return err
	}
	// Only forward: the commits of the agent follow the commit the repo stands at.
	take := command.Command{
		Dir:  f.Repo(),
		Name: "git",
		Args: []string{"-c", "core.hooksPath=/dev/null", "pull", "--quiet", "--ff-only", bundle, branch},
	}
	return f.Runner.Run(ctx, take)
}

// Push hands the branch to the Git host of the repo. No hook of the repo runs, and the branch is named in full on
// both sides.
func (f Folder) Push(ctx context.Context, branch string) error {
	if err := issue.CheckBranch(branch); err != nil {
		return err
	}
	ref := "refs/heads/" + branch
	return f.Runner.Run(ctx, f.Host.Git(f.Repo(), "-c", "core.hooksPath=/dev/null", "push", "--quiet", "origin", ref+":"+ref))
}

// OpenPullRequest opens a pull request for the branch at the Git host, with the given title and the text of the
// given file as its description, and hands back its address.
func (f Folder) OpenPullRequest(ctx context.Context, branch, title, descriptionFile string) (string, error) {
	if err := issue.CheckBranch(branch); err != nil {
		return "", err
	}
	address, err := command.Output(ctx, f.Runner, f.Host.PullRequest(f.Repo(), branch, title, descriptionFile))
	if err != nil {
		return "", err
	}
	// The address comes from outside: it is checked before it is kept or shown.
	if err := issue.CheckPullRequest(address); err != nil {
		return "", err
	}
	return address, nil
}

// Check runs the check of the stack in the app container: it says whether the environment is ready for work.
func (f Folder) Check(ctx context.Context) error {
	return f.Runner.Run(ctx, f.exec("mosaic", "check"))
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

// compose is a command of Docker Compose for the folder: under the folder's own name, with the repo as the folder
// of the project, with the image Mosaic wrote down, and with the services of the stack only. The image comes from
// a file of its own, so that Docker Compose does not read a .env of the repo.
func (f Folder) compose(args ...string) command.Command {
	base := []string{
		"compose", "--project-name", f.Name, "--project-directory", repoDir,
		"--env-file", stackDir + "/" + valuesFile, "--file", stackDir + "/" + composeFile,
	}
	return command.Command{Dir: f.Path, Name: "docker", Args: append(base, args...)}
}
