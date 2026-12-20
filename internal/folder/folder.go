// Package folder is the project folder of one piece of work: the code from Git, the files of the stack beside
// it, the services in containers. And it takes all of it away again.
//
// No folder of the machine is mounted into a container. The code goes into the app container as a bundle of Git,
// one file that holds commits and nothing else, and the commits of the agent come back the same way.
//
//	work/<name>/repo/                 the code of the project, as Git cloned it: no container sees it
//	work/<name>/stack/compose.yaml    the services of the stack
//	work/<name>/stack/.env            the image they start from, the name for the commits and the time they live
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
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/agentic-software-engineers/mosaic/internal/command"
	"github.com/agentic-software-engineers/mosaic/internal/fault"
	"github.com/agentic-software-engineers/mosaic/internal/host"
	"github.com/agentic-software-engineers/mosaic/internal/issue"
	"github.com/agentic-software-engineers/mosaic/internal/project"
	"github.com/agentic-software-engineers/mosaic/internal/stack"
	"github.com/agentic-software-engineers/mosaic/internal/store"
)

// ErrEmpty is the error for a repo without a commit: it has no state a branch could start from.
var ErrEmpty = fault.Failed("the repo is empty: it needs a first commit before an issue can be built")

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
var ErrCommit = fault.Failed("Git did not name the commit the repo stands at")

// commit is the name of a commit as Git prints it.
var commit = regexp.MustCompile(`^[0-9a-f]{40,64}$`)

// service is the service of a stack in whose container the work is done.
const service = "app"

// The places in the app container that take what the program hands in. All but the last lie in the volume of the
// container, on the disk.
const (
	// codeDir is where the code of the project lies and the agent works.
	codeDir = "/workspace/build"
	// bundleFile is the bundle that carries the code in. It lies there until it is cloned.
	bundleFile = "/workspace/bundle/" + inBundle
	// IssueFile is the file that holds the title and the description of an issue.
	IssueFile = "/workspace/issue/issue.md"
	// Documents is the folder that takes the documents of an issue.
	Documents = "/workspace/issue/input"
	// trustFile is the file of certificates the agent is to trust as well. It lies in the memory.
	trustFile = "/tmp/mosaic/ca.crt"
)

// noHooks keeps Git from running a hook of the repo.
const noHooks = "core.hooksPath=/dev/null"

// Folder is the project folder of one piece of work.
type Folder struct {
	// Path is where the folder lies: work/<name> in the store.
	Path    string
	Project project.Project
	// Host is the kind of Git host the repo of the project lies at.
	Host host.Host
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
	at, err := host.Of(p.Host)
	if err != nil {
		return Folder{}, err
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

// Clone fetches the code of the project into the folder. A repo without a commit is refused: it has no state a
// branch could start from. A clone that an earlier try left half done is made anew.
func (f Folder) Clone(ctx context.Context) error {
	clone, err := f.Host.Git(f.Path, "clone", "--quiet").WithValues(f.Project.Repo, f.Repo())
	if err != nil {
		return err
	}
	if err := os.RemoveAll(f.Repo()); err != nil {
		return err
	}
	if err := os.MkdirAll(f.Path, 0o750); err != nil {
		return err
	}
	if err := f.Runner.Run(ctx, clone); err != nil {
		return err
	}
	// Git ends with 1 when the name HEAD stands for no commit.
	has, err := command.Asks(ctx, f.Runner, f.git("rev-parse", "--verify", "--quiet", "HEAD"))
	if err != nil {
		return err
	}
	if !has {
		return ErrEmpty
	}
	return nil
}

// Switch puts the code on the branch of an issue: the branch of that name the repo has at its host, else a new
// one from where the clone stands. It reports whether it made the branch.
func (f Folder) Switch(ctx context.Context, branch string) (made bool, err error) {
	if err := issue.CheckBranch(branch); err != nil {
		return false, err
	}
	// Git ends with 1 when the repo has no branch of this name.
	known, err := command.Asks(ctx, f.Runner, f.git("rev-parse", "--verify", "--quiet", "refs/remotes/origin/"+branch))
	if err != nil {
		return false, err
	}
	if known {
		return false, f.Runner.Run(ctx, f.git("switch", "--quiet", branch))
	}
	return true, f.Runner.Run(ctx, f.git("switch", "--quiet", "--create", branch))
}

// Start writes the files of the stack beside the code, starts the services of the stack and waits until they
// run. The commits of the agent are written for the given author, and the containers end by themselves after
// the given time. Services the repo brings itself are not started.
func (f Folder) Start(ctx context.Context, author host.Account, lifetime time.Duration) error {
	if err := f.writeStack(author, lifetime); err != nil {
		return err
	}
	return f.Runner.Run(ctx, f.compose("up", "--detach", "--wait", "--wait-timeout", startTimeout))
}

// writeStack writes the services of the stack and the values they need from Mosaic: the image, the author of the
// commits and the time the containers live, in seconds. The name stands in single quotes, which keep a space in
// it; the host block lets no name through that holds a quote.
func (f Folder) writeStack(author host.Account, lifetime time.Duration) error {
	files, err := stack.Files(f.Project.Stack)
	if err != nil {
		return err
	}
	services, err := fs.ReadFile(files, composeFile)
	if err != nil {
		return err
	}
	if err := store.Write(f.stackFile(composeFile), services); err != nil {
		return err
	}
	values := fmt.Sprintf("MOSAIC_IMAGE=%s\nMOSAIC_AUTHOR_NAME='%s'\nMOSAIC_AUTHOR_EMAIL=%s\nMOSAIC_LIFETIME=%d\n",
		f.Image, author.Name, author.Email, int(lifetime.Seconds()))
	return store.Write(f.stackFile(valuesFile), []byte(values))
}

// HandIn brings the code into the app container, on the branch of the issue. Git packs the branch into a bundle,
// the bundle goes into the container, and Git in the container clones from it into the folder of the code: so the
// code there belongs to the user of the container. What an earlier try left in that folder is emptied first.
func (f Folder) HandIn(ctx context.Context, branch string) error {
	if err := issue.CheckBranch(branch); err != nil {
		return err
	}
	bundle := f.stackFile(inBundle)
	if err := f.Runner.Run(ctx, f.git("bundle", "create", "--quiet", bundle, branch)); err != nil {
		return err
	}
	if err := f.put(ctx, bundleFile, bundle); err != nil {
		return err
	}
	// The bundle is deleted once it is cloned: the container holds the code once.
	clone := `find ` + codeDir + ` -mindepth 1 -delete && git clone --quiet --branch "$1" ` + bundleFile + ` ` + codeDir + ` && rm ` + bundleFile
	return f.Runner.Run(ctx, f.exec(nil, "sh", "-c", clone, "sh", branch))
}

// HandInIssue brings an issue into the app container: its text, and its documents, which are the files of the
// given names from the given folder of the machine.
func (f Folder) HandInIssue(ctx context.Context, text, dir string, names []string) error {
	if err := f.write(ctx, IssueFile, strings.NewReader(text)); err != nil {
		return err
	}
	for _, name := range names {
		if err := f.put(ctx, Documents+"/"+name, filepath.Join(dir, name)); err != nil {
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
	// TrustVariable names the variable from which the program of the agent reads that file.
	TrustVariable string
}

// Work lets the coding agent work in the app container until it ends. What the agent prints is its report: the
// exit code alone says whether it ended well.
func (f Folder) Work(ctx context.Context, w Work) error {
	var env []string
	if w.Trust != "" && w.TrustVariable != "" {
		if err := f.put(ctx, trustFile, w.Trust); err != nil {
			return err
		}
		env = []string{w.TrustVariable + "=" + trustFile}
	}
	start := f.exec(env, w.Command...)
	start.In = strings.NewReader(w.Task)
	return f.Runner.Run(ctx, start)
}

// put writes a file of the machine into the app container, at the given path there.
func (f Folder) put(ctx context.Context, inside, path string) (err error) {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	return f.write(ctx, inside, file)
}

// write writes a content into a file of the app container, at the given path there. The path is given to the
// shell as a value, never as a part of its script.
func (f Folder) write(ctx context.Context, inside string, content io.Reader) error {
	write := f.exec(nil, "sh", "-c", `mkdir -p "$(dirname "$1")" && cat > "$1"`, "sh", inside)
	write.In = content
	return f.Runner.Run(ctx, write)
}

// exec is a command that runs in the app container, as the user of the image, with the given variables on top of
// the ones of the container.
func (f Folder) exec(env []string, args ...string) command.Command {
	exec := []string{"exec", "--no-TTY"}
	for _, variable := range env {
		exec = append(exec, "--env", variable)
	}
	return f.compose(append(append(exec, service), args...)...)
}

// git is a command of Git in the repo that does not talk to the host.
func (f Folder) git(args ...string) command.Command {
	return command.Command{Dir: f.Repo(), Name: "git", Args: args}
}

// stackFile is the path of a file Mosaic writes for the stack, beside the repo.
func (f Folder) stackFile(name string) string {
	return filepath.Join(f.Path, stackDir, name)
}

// FetchCommits brings the commits of the agent out of the app container and onto the branch in the repo. Git in
// the container packs what the branch gained since the code was handed in and prints the bundle, which is written
// to a file beside the repo, and Git in the repo takes the commits from it. A bundle holds commits only: no
// setting and no hook of the container reaches the repo. A branch the agent rewrote instead of adding to is
// refused.
func (f Folder) FetchCommits(ctx context.Context, branch string) (err error) {
	if err := issue.CheckBranch(branch); err != nil {
		return err
	}
	// The repo was not touched since the code was handed in: it stands where the agent started.
	start, err := command.Output(ctx, f.Runner, f.git("rev-parse", "--verify", "HEAD"))
	if err != nil {
		return err
	}
	if !commit.MatchString(start) {
		return ErrCommit
	}
	bundle := f.stackFile(outBundle)
	file, err := os.OpenFile(bundle, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	// A hyphen in place of a file lets Git print the bundle. Git refuses to pack a bundle without a commit: an
	// agent that committed nothing ends the run here.
	pack := f.exec(nil, "git", "bundle", "create", "--quiet", "-", start+".."+branch)
	pack.Out = file
	if err := errors.Join(f.Runner.Run(ctx, pack), file.Close()); err != nil {
		return err
	}
	// Only forward: the commits of the agent follow the commit the repo stands at.
	return f.Runner.Run(ctx, f.git("-c", noHooks, "pull", "--quiet", "--ff-only", bundle, branch))
}

// Push hands the branch to the Git host of the repo. No hook of the repo runs, and the branch is named in full on
// both sides.
func (f Folder) Push(ctx context.Context, branch string) error {
	if err := issue.CheckBranch(branch); err != nil {
		return err
	}
	ref := "refs/heads/" + branch
	return f.Runner.Run(ctx, f.Host.Git(f.Repo(), "-c", noHooks, "push", "--quiet", "origin", ref+":"+ref))
}

// OpenPullRequest opens a pull request for the branch at the Git host, with the given title and the text of the
// given file as its description, and hands back its address.
func (f Folder) OpenPullRequest(ctx context.Context, branch, title, descriptionFile string) (string, error) {
	if err := issue.CheckBranch(branch); err != nil {
		return "", err
	}
	open, err := f.Host.PullRequest(f.Repo(), f.Project.Repo, branch, title, descriptionFile)
	if err != nil {
		return "", err
	}
	address, err := command.Output(ctx, f.Runner, open)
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
	return f.Runner.Run(ctx, f.exec(nil, "mosaic", "check"))
}

// Stop stops the containers of the folder and keeps them, with their data: whatever ran in them ends, and a
// later start goes on with what they hold.
func (f Folder) Stop(ctx context.Context) error {
	stop := command.Command{Dir: filepath.Dir(f.Path), Name: "docker", Args: []string{"compose", "--project-name", f.Name, "stop"}}
	return f.Runner.Run(ctx, stop)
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
	// No container writes into the folder: Mosaic made every file in it and deletes them itself.
	return os.RemoveAll(f.Path)
}

// compose is a command of Docker Compose for the folder: under the folder's own name, with the values Mosaic
// wrote down, and with the services of the stack only. Nothing of the repo takes part in it.
func (f Folder) compose(args ...string) command.Command {
	base := []string{
		"compose", "--project-name", f.Name,
		"--env-file", stackDir + "/" + valuesFile, "--file", stackDir + "/" + composeFile,
	}
	return command.Command{Dir: f.Path, Name: "docker", Args: append(base, args...)}
}
