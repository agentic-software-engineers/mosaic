package folder_test

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/agentic-software-engineers/mosaic/internal/command"
	"github.com/agentic-software-engineers/mosaic/internal/commandtest"
	"github.com/agentic-software-engineers/mosaic/internal/folder"
	"github.com/agentic-software-engineers/mosaic/internal/host"
	"github.com/agentic-software-engineers/mosaic/internal/issue"
	"github.com/agentic-software-engineers/mosaic/internal/project"
	"github.com/agentic-software-engineers/mosaic/internal/stack"
	"github.com/agentic-software-engineers/mosaic/internal/store"
	"github.com/agentic-software-engineers/mosaic/internal/storetest"
)

// author is whom the commits of the tests are written for.
var author = host.Account{Name: "Shop Developer", Email: "12345+shop-dev@users.noreply.example.com"}

// stackImage is the image the folders of the tests run with.
const stackImage = "mosaic-plain:0123456789ab"

// open is the folder of the project shop in a new store, with a stand-in for the programs of the machine.
func open(t *testing.T) (folder.Folder, *commandtest.Fake, string) {
	t.Helper()
	root := t.TempDir()
	machine := &commandtest.Fake{}
	f, err := folder.Open(store.Open(root), storetest.Shop(), stackImage, machine)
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
	// The code of the project gets a folder of its own, so that nothing of Mosaic lies in it.
	if want := filepath.Join(root, "work", "shop", "repo"); f.Repo() != want {
		t.Errorf("Repo = %q, want %q", f.Repo(), want)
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
	blog := storetest.Shop()
	blog.Name = "blog"

	first, err1 := folder.Open(store.Open(root), storetest.Shop(), stackImage, machine)
	again, err2 := folder.Open(store.Open(root), storetest.Shop(), stackImage, machine)
	other, err3 := folder.Open(store.Open(root), blog, stackImage, machine)
	elsewhere, err4 := folder.Open(store.Open(t.TempDir()), storetest.Shop(), stackImage, machine)

	if err := errors.Join(err1, err2, err3, err4); err != nil {
		t.Fatalf("Open = %v", err)
	}
	if first.Name != again.Name || first.Name == other.Name || first.Name == elsewhere.Name {
		t.Errorf("the names are %q, %q again, %q for another project and %q in another store, want the first two the same and the others different",
			first.Name, again.Name, other.Name, elsewhere.Name)
	}
}

func TestOpenRefusesAProjectWhoseNameCannotNameAFolder(t *testing.T) {
	machine := &commandtest.Fake{}
	unnamed := storetest.Shop()
	unnamed.Name = "../shop"

	_, name := folder.Open(store.Open(t.TempDir()), unnamed, stackImage, machine)

	if !errors.Is(name, project.ErrName) {
		t.Errorf("Open = %v, want %v", name, project.ErrName)
	}
}

func TestCloneFetchesTheRepoWithTheTokenOfGh(t *testing.T) {
	f, machine, root := open(t)

	err := f.Clone(t.Context())

	if err != nil {
		t.Fatalf("Clone = %v", err)
	}
	want := []string{
		"git -c credential.helper= -c credential.helper=!gh auth git-credential clone --quiet https://example.com/team/shop.git " + f.Repo(),
		"git rev-parse --verify --quiet HEAD",
	}
	if !reflect.DeepEqual(machine.Calls, want) {
		t.Fatalf("the commands were %q, want %q", machine.Calls, want)
	}
	clone := machine.Commands[0]
	if want := filepath.Join(root, "work", "shop"); clone.Dir != want {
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

func TestCloneMakesACloneAnewThatAnEarlierTryLeft(t *testing.T) {
	f, machine, _ := open(t)
	left := filepath.Join(f.Repo(), "half-a-clone")
	if err := os.MkdirAll(left, 0o750); err != nil {
		t.Fatal(err)
	}
	gone := false
	machine.On("git -c credential.helper=", func(context.Context, command.Command) error {
		_, err := os.Stat(f.Repo())
		gone = os.IsNotExist(err)
		return nil
	})

	err := f.Clone(t.Context())

	if err != nil || !gone {
		t.Errorf("Clone = %v and the old clone was gone before git ran: %v, want it removed first", err, gone)
	}
}

func TestStopStopsTheContainersAndKeepsThem(t *testing.T) {
	f, machine, root := open(t)

	err := f.Stop(t.Context())

	if err != nil {
		t.Fatalf("Stop = %v", err)
	}
	// By the name of the folder alone, from the folder above: no file of the project is read for it.
	if stop := only(t, machine, "docker compose --project-name "+f.Name+" stop"); stop.Dir != filepath.Join(root, "work") {
		t.Errorf("docker ran in %q, want the folder above the project folder", stop.Dir)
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

func TestCloneRefusesARepoWithoutACommit(t *testing.T) {
	cases := []struct {
		name   string
		answer commandtest.Answer
		want   error
		code   int
	}{
		{"a commit", nil, nil, 0},
		// Git ends with 1 when the name HEAD stands for no commit.
		{"no commit, the repo is empty", commandtest.Fail(1), folder.ErrEmpty, -1},
		{"no repo in the folder", commandtest.Fail(128), nil, 128},
	}
	for _, c := range cases {
		f, machine, _ := open(t)
		machine.On("git rev-parse", c.answer)

		err := f.Clone(t.Context())

		if (c.want != nil && !errors.Is(err, c.want)) || command.Code(err) != c.code {
			t.Errorf("%s: Clone = %v, want the error %v with the exit code %d", c.name, err, c.want, c.code)
		}
		if asked := machine.Commands[len(machine.Commands)-1]; asked.String() != "git rev-parse --verify --quiet HEAD" || asked.Dir != f.Repo() {
			t.Errorf("%s: the last command was %q in %q, want the question for a commit in the repo %q", c.name, asked, asked.Dir, f.Repo())
		}
	}
}

func TestSwitchTakesTheBranchTheRepoHas(t *testing.T) {
	f, machine, _ := open(t)

	made, err := f.Switch(t.Context(), "feat/notes")

	want := []string{
		"git rev-parse --verify --quiet refs/remotes/origin/feat/notes",
		"git switch --quiet feat/notes",
	}
	if err != nil || made || !reflect.DeepEqual(machine.Calls, want) {
		t.Errorf("Switch = made %v, %v after the commands %q, want the branch taken by %q", made, err, machine.Calls, want)
	}
	for _, c := range machine.Commands {
		if c.Dir != f.Repo() {
			t.Errorf("%s ran in %q, want the repo %q", c, c.Dir, f.Repo())
		}
	}
}

func TestSwitchMakesABranchTheRepoDoesNotHave(t *testing.T) {
	f, machine, _ := open(t)
	// Git ends with 1 when the name stands for no commit.
	machine.On("git rev-parse", commandtest.Fail(1))

	made, err := f.Switch(t.Context(), "feat/notes")

	if last := machine.Calls[len(machine.Calls)-1]; err != nil || !made || last != "git switch --quiet --create feat/notes" {
		t.Errorf("Switch = made %v, %v with the last command %q, want the branch made", made, err, last)
	}
}

func TestSwitchRefusesABranchOfAnotherFormAndHandsBackAFailureOfGit(t *testing.T) {
	f, machine, _ := open(t)

	_, form := f.Switch(t.Context(), "--orphan")

	if !errors.Is(form, issue.ErrBranch) || len(machine.Calls) != 0 {
		t.Errorf("Switch = %v after the commands %q, want %v and no command", form, machine.Calls, issue.ErrBranch)
	}
	machine.On("git rev-parse", commandtest.Fail(128))
	if _, err := f.Switch(t.Context(), "feat/notes"); command.Code(err) != 128 || len(machine.Calls) != 1 {
		t.Errorf("Switch = %v after the commands %q, want the exit code 128 of git and no switch", err, machine.Calls)
	}
}

// compose is how every command of Docker Compose for a folder starts: its own name for the containers, and the
// values and services Mosaic wrote beside the repo.
func compose(f folder.Folder) string {
	return "docker compose --project-name " + f.Name + " --env-file stack/.env --file stack/compose.yaml"
}

// written reads a file Mosaic wrote for the stack beside the repo.
func written(t *testing.T, f folder.Folder, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(f.Path, "stack", name))
	if err != nil {
		t.Fatalf("the file %s of the stack gives %v", name, err)
	}
	return string(data)
}

func TestStartWritesTheServicesAndTheValuesBesideTheRepo(t *testing.T) {
	f, _, _ := open(t)

	err := f.Start(t.Context(), author, 90*time.Minute)

	if err != nil {
		t.Fatalf("Start = %v", err)
	}
	files, _ := stack.Files("plain")
	services, _ := fs.ReadFile(files, "compose.yaml")
	if got := written(t, f, "compose.yaml"); len(services) == 0 || got != string(services) {
		t.Errorf("stack/compose.yaml reads %q, want the services of the stack plain", got)
	}
	// The name stands in single quotes, so that the space in it stays.
	want := "MOSAIC_IMAGE=" + stackImage + "\n" +
		"MOSAIC_AUTHOR_NAME='Shop Developer'\n" +
		"MOSAIC_AUTHOR_EMAIL=12345+shop-dev@users.noreply.example.com\n" +
		// The time the containers live, in seconds.
		"MOSAIC_LIFETIME=5400\n"
	if got := written(t, f, ".env"); got != want {
		t.Errorf("stack/.env reads %q, want %q", got, want)
	}
	// Nothing of it lies in the code of the project.
	if _, err := os.Stat(f.Repo()); !os.IsNotExist(err) {
		t.Errorf("the repo gives %v, want nothing written into it", err)
	}
}

func TestStartStartsTheServicesOfTheStackAndWaitsForThem(t *testing.T) {
	f, machine, _ := open(t)

	err := f.Start(t.Context(), author, 90*time.Minute)

	if err != nil {
		t.Fatalf("Start = %v", err)
	}
	if up := only(t, machine, compose(f)+" up --detach --wait --wait-timeout 120"); up.Dir != f.Path {
		t.Errorf("docker ran in %q, want the folder %q", up.Dir, f.Path)
	}
}

func TestStartNeedsAStackMosaicBringsAlong(t *testing.T) {
	f, machine, _ := open(t)
	f.Project.Stack = "rust"

	err := f.Start(t.Context(), author, 90*time.Minute)

	if !errors.Is(err, stack.ErrNoStack) || len(machine.Calls) != 0 {
		t.Errorf("Start = %v after the commands %q, want %v and no command", err, machine.Calls, stack.ErrNoStack)
	}
}

func TestHandInBringsTheBranchIntoTheContainerAsABundle(t *testing.T) {
	f, machine, _ := open(t)
	machine.On("git bundle create", commandtest.Pack("the commits of the branch"))
	received := ""
	machine.On(compose(f)+" exec --no-TTY app sh -c mkdir", func(_ context.Context, c command.Command) error {
		content, err := io.ReadAll(c.In)
		received = string(content)
		return err
	})

	err := f.HandIn(t.Context(), "feat/notes")

	want := []string{
		"git bundle create --quiet " + filepath.Join(f.Path, "stack", "in.bundle") + " feat/notes",
		compose(f) + ` exec --no-TTY app sh -c mkdir -p "$(dirname "$1")" && cat > "$1" sh /workspace/bundle/in.bundle`,
		compose(f) + ` exec --no-TTY app sh -c find /workspace/build -mindepth 1 -delete && git clone --quiet --branch "$1" /workspace/bundle/in.bundle /workspace/build && rm /workspace/bundle/in.bundle sh feat/notes`,
	}
	if err != nil || !reflect.DeepEqual(machine.Calls, want) {
		t.Fatalf("HandIn = %v after the commands\n%s\nwant\n%s", err, strings.Join(machine.Calls, "\n"), strings.Join(want, "\n"))
	}
	if received != "the commits of the branch" {
		t.Errorf("the container received %q, want the bundle Git packed", received)
	}
	// Git packs in the repo, the two other commands run from the project folder.
	if packed, written := machine.Commands[0], machine.Commands[1]; packed.Dir != f.Repo() || written.Dir != f.Path {
		t.Errorf("the commands ran in %q and %q, want the repo and the project folder", packed.Dir, written.Dir)
	}
}

func TestHandInEndsAtTheCommandThatFails(t *testing.T) {
	cases := []struct {
		name, fails string
		ran         int
	}{
		{"the packing", "git bundle create", 1},
		{"the writing into the container", "docker compose", 2},
	}
	for _, c := range cases {
		f, machine, _ := open(t)
		machine.On("git bundle create", commandtest.Pack("the commits of the branch"))
		machine.On(c.fails, commandtest.Fail(7))

		err := f.HandIn(t.Context(), "feat/notes")

		if command.Code(err) != 7 || len(machine.Calls) != c.ran {
			t.Errorf("%s: HandIn = %v after %d commands, want the exit code 7 after %d", c.name, err, len(machine.Calls), c.ran)
		}
	}
}

func TestHandInRefusesABranchOfAnotherForm(t *testing.T) {
	f, machine, _ := open(t)

	err := f.HandIn(t.Context(), "$(reboot)")

	if !errors.Is(err, issue.ErrBranch) || len(machine.Calls) != 0 {
		t.Errorf("HandIn = %v after the commands %q, want %v and no command", err, machine.Calls, issue.ErrBranch)
	}
}

// file writes a file of the given content into a folder of its own and returns the folder.
func file(t *testing.T, name, content string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

// receiving keeps what the stand-in for Docker is given as the input of every command.
func receiving(machine *commandtest.Fake) *[]string {
	received := &[]string{}
	machine.On("docker compose", func(_ context.Context, c command.Command) error {
		if c.In == nil {
			*received = append(*received, "")
			return nil
		}
		content, err := io.ReadAll(c.In)
		*received = append(*received, string(content))
		return err
	})
	return received
}

func TestHandInIssueWritesTheIssueAndEveryDocumentIntoTheContainer(t *testing.T) {
	f, machine, _ := open(t)
	received := receiving(machine)
	dir := file(t, "concept.md", "the concept")
	if err := os.WriteFile(filepath.Join(dir, "sketch.txt"), []byte("the sketch"), 0o600); err != nil {
		t.Fatal(err)
	}

	err := f.HandInIssue(t.Context(), "# Notes\n", dir, []string{"concept.md", "sketch.txt"})

	want := []string{
		compose(f) + ` exec --no-TTY app sh -c mkdir -p "$(dirname "$1")" && cat > "$1" sh /workspace/issue/issue.md`,
		compose(f) + ` exec --no-TTY app sh -c mkdir -p "$(dirname "$1")" && cat > "$1" sh /workspace/issue/input/concept.md`,
		compose(f) + ` exec --no-TTY app sh -c mkdir -p "$(dirname "$1")" && cat > "$1" sh /workspace/issue/input/sketch.txt`,
	}
	if err != nil || !reflect.DeepEqual(machine.Calls, want) || !reflect.DeepEqual(*received, []string{"# Notes\n", "the concept", "the sketch"}) {
		t.Errorf("HandInIssue = %v after the commands %q with the inputs %q, want %q with the issue and both documents", err, machine.Calls, *received, want)
	}
}

func TestHandInIssueEndsAtADocumentThatIsMissingOrNotWritten(t *testing.T) {
	f, machine, _ := open(t)
	dir := file(t, "concept.md", "the concept")

	missing := f.HandInIssue(t.Context(), "# Notes\n", dir, []string{"sketch.txt", "concept.md"})

	// The issue is written, then the first document is missing.
	if !errors.Is(missing, fs.ErrNotExist) || len(machine.Calls) != 1 {
		t.Errorf("HandInIssue = %v after the commands %q, want the missing file named and no command after the issue", missing, machine.Calls)
	}
	machine.On("docker compose", commandtest.Fail(1))
	if err := f.HandInIssue(t.Context(), "# Notes\n", dir, []string{"concept.md"}); command.Code(err) != 1 {
		t.Errorf("HandInIssue = %v, want the exit code 1 of docker", err)
	}
}

func TestWorkStartsTheAgentInTheAppContainerWithItsTask(t *testing.T) {
	f, machine, _ := open(t)
	received := receiving(machine)

	err := f.Work(t.Context(), folder.Work{Command: []string{"claude", "--print"}, Task: "Build the issue."})

	if err != nil || !reflect.DeepEqual(*received, []string{"Build the issue."}) {
		t.Fatalf("Work = %v with the inputs %q, want the task as the input of the agent", err, *received)
	}
	if start := only(t, machine, compose(f)+" exec --no-TTY app claude --print"); start.Dir != f.Path {
		t.Errorf("docker ran in %q, want the folder %q", start.Dir, f.Path)
	}
}

func TestWorkHandsTheCertificatesOfTheMachineToTheAgent(t *testing.T) {
	f, machine, _ := open(t)
	received := receiving(machine)
	trust := filepath.Join(file(t, "machine.crt", "the certificates"), "machine.crt")

	// The variable is the one the agent names: the folder knows no name of its own.
	err := f.Work(t.Context(), folder.Work{Command: []string{"agent", "--print"}, Task: "Build the issue.", Trust: trust, TrustVariable: "SSL_CERT_FILE"})

	want := []string{
		compose(f) + ` exec --no-TTY app sh -c mkdir -p "$(dirname "$1")" && cat > "$1" sh /tmp/mosaic/ca.crt`,
		compose(f) + " exec --no-TTY --env SSL_CERT_FILE=/tmp/mosaic/ca.crt app agent --print",
	}
	if err != nil || !reflect.DeepEqual(machine.Calls, want) || !reflect.DeepEqual(*received, []string{"the certificates", "Build the issue."}) {
		t.Errorf("Work = %v after the commands %q with the inputs %q, want %q with the certificates and the task", err, machine.Calls, *received, want)
	}
}

func TestWorkHandsNoCertificatesToAnAgentThatNamesNoVariableForThem(t *testing.T) {
	f, machine, _ := open(t)
	trust := filepath.Join(file(t, "machine.crt", "the certificates"), "machine.crt")

	err := f.Work(t.Context(), folder.Work{Command: []string{"agent"}, Task: "x", Trust: trust})

	if err != nil {
		t.Fatalf("Work = %v", err)
	}
	only(t, machine, compose(f)+" exec --no-TTY app agent")
}

func TestWorkHandsBackTheExitCodeOfTheAgentAndStartsNoneWithoutItsCertificates(t *testing.T) {
	f, machine, _ := open(t)

	missing := f.Work(t.Context(), folder.Work{Command: []string{"claude"}, Task: "x", Trust: filepath.Join(t.TempDir(), "missing.crt"), TrustVariable: "NODE_EXTRA_CA_CERTS"})

	if !errors.Is(missing, fs.ErrNotExist) || len(machine.Calls) != 0 {
		t.Errorf("Work = %v after the commands %q, want the missing file named and no agent started", missing, machine.Calls)
	}
	machine.On("docker compose", commandtest.Fail(3))
	if err := f.Work(t.Context(), folder.Work{Command: []string{"claude"}, Task: "x"}); command.Code(err) != 3 {
		t.Errorf("Work = %v, want the exit code 3 of the agent", err)
	}
}

// standing lets the stand-in for Git name the commit the repo stands at, and makes the folder of the stack that
// takes the bundle.
func standing(t *testing.T, f folder.Folder, machine *commandtest.Fake) {
	t.Helper()
	machine.On("git rev-parse --verify HEAD", commandtest.Print(commandtest.Commit+"\n"))
	if err := os.MkdirAll(filepath.Join(f.Path, "stack"), 0o750); err != nil {
		t.Fatal(err)
	}
}

func TestFetchCommitsBringsWhatTheBranchGainedOutAsABundle(t *testing.T) {
	f, machine, _ := open(t)
	standing(t, f, machine)
	machine.On(compose(f)+" exec --no-TTY app git bundle create", commandtest.Print("the commits of the agent"))

	err := f.FetchCommits(t.Context(), "feat/notes")

	bundle := filepath.Join(f.Path, "stack", "out.bundle")
	want := []string{
		"git rev-parse --verify HEAD",
		compose(f) + " exec --no-TTY app git bundle create --quiet - " + commandtest.Commit + "..feat/notes",
		"git -c core.hooksPath=/dev/null pull --quiet --ff-only " + bundle + " feat/notes",
	}
	if err != nil || !reflect.DeepEqual(machine.Calls, want) {
		t.Fatalf("FetchCommits = %v after the commands\n%s\nwant\n%s", err, strings.Join(machine.Calls, "\n"), strings.Join(want, "\n"))
	}
	if got, read := os.ReadFile(bundle); read != nil || string(got) != "the commits of the agent" {
		t.Errorf("the bundle on the machine reads %q, %v, want what Git in the container printed", got, read)
	}
	// Git asks and takes in the repo.
	if asked, taken := machine.Commands[0], machine.Commands[2]; asked.Dir != f.Repo() || taken.Dir != f.Repo() {
		t.Errorf("git ran in %q and %q, want the repo %q twice", asked.Dir, taken.Dir, f.Repo())
	}
}

func TestFetchCommitsEndsAtTheCommandThatFails(t *testing.T) {
	cases := []struct {
		name, fails string
		ran         int
	}{
		{"the question for the commit", "git rev-parse", 1},
		// Git refuses to pack a bundle without a commit: an agent that committed nothing ends the run here.
		{"the packing in the container", "docker compose", 2},
		{"the taking of the commits", "git -c core.hooksPath=/dev/null pull", 3},
	}
	for _, c := range cases {
		f, machine, _ := open(t)
		standing(t, f, machine)
		machine.On(c.fails, commandtest.Fail(128))

		err := f.FetchCommits(t.Context(), "feat/notes")

		if command.Code(err) != 128 || len(machine.Calls) != c.ran {
			t.Errorf("%s: FetchCommits = %v after %d commands, want the exit code 128 after %d", c.name, err, len(machine.Calls), c.ran)
		}
	}
}

func TestFetchCommitsRefusesWhatIsNoCommitAndNoBranch(t *testing.T) {
	f, machine, _ := open(t)
	standing(t, f, machine)
	machine.On("git rev-parse --verify HEAD", commandtest.Print("--all\n"))

	answer := f.FetchCommits(t.Context(), "feat/notes")
	branch := f.FetchCommits(t.Context(), "feat/notes --all")

	if !errors.Is(answer, folder.ErrCommit) || !errors.Is(branch, issue.ErrBranch) || len(machine.Calls) != 1 {
		t.Errorf("FetchCommits = %v and %v after the commands %q, want %v, %v and nothing packed", answer, branch, machine.Calls, folder.ErrCommit, issue.ErrBranch)
	}
}

func TestPushHandsTheBranchToTheHostWithoutAHook(t *testing.T) {
	f, machine, _ := open(t)

	err := f.Push(t.Context(), "feat/notes")

	if err != nil {
		t.Fatalf("Push = %v", err)
	}
	push := only(t, machine, "git -c credential.helper= -c credential.helper=!gh auth git-credential -c core.hooksPath=/dev/null "+
		"push --quiet origin refs/heads/feat/notes:refs/heads/feat/notes")
	if push.Dir != f.Repo() || !reflect.DeepEqual(push.Set, []string{"GIT_TERMINAL_PROMPT=0"}) {
		t.Errorf("git ran in %q with the variables %q, want the repo %q and no question in the terminal", push.Dir, push.Set, f.Repo())
	}
}

func TestPushRefusesABranchOfAnotherFormAndHandsBackAFailureOfGit(t *testing.T) {
	f, machine, _ := open(t)

	form := f.Push(t.Context(), "main")

	if !errors.Is(form, issue.ErrBranch) || len(machine.Calls) != 0 {
		t.Errorf("Push = %v after the commands %q, want %v and no command", form, machine.Calls, issue.ErrBranch)
	}
	machine.On("git", commandtest.Fail(1))
	if err := f.Push(t.Context(), "feat/notes"); command.Code(err) != 1 {
		t.Errorf("Push = %v, want the exit code 1 of git", err)
	}
}

func TestOpenPullRequestHandsBackTheAddressTheHostPrints(t *testing.T) {
	f, machine, _ := open(t)
	machine.On("gh pr create", commandtest.Print("https://example.com/team/shop/pull/7\n"))

	address, err := f.OpenPullRequest(t.Context(), "feat/notes", "Notes", "/store/issue.md")

	if err != nil || address != "https://example.com/team/shop/pull/7" {
		t.Fatalf("OpenPullRequest = %q, %v, want the address of the pull request", address, err)
	}
	if opened := only(t, machine, "gh pr create --repo example.com/team/shop --head feat/notes --title=Notes --body-file /store/issue.md"); opened.Dir != f.Repo() {
		t.Errorf("gh ran in %q, want the repo %q", opened.Dir, f.Repo())
	}
}

func TestOpenPullRequestRefusesAnAnswerThatIsNoAddressAndHandsBackAFailure(t *testing.T) {
	f, machine, _ := open(t)
	machine.On("gh pr create", commandtest.Print("Creating pull request for feat/notes into main\n"))

	address, err := f.OpenPullRequest(t.Context(), "feat/notes", "Notes", "/store/issue.md")

	if !errors.Is(err, issue.ErrPullRequest) || address != "" {
		t.Errorf("OpenPullRequest = %q, %v, want %v and no address", address, err, issue.ErrPullRequest)
	}
	machine.On("gh pr create", commandtest.Fail(1))
	if _, err := f.OpenPullRequest(t.Context(), "feat/notes", "Notes", "/store/issue.md"); command.Code(err) != 1 {
		t.Errorf("OpenPullRequest = %v, want the exit code 1 of gh", err)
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

func TestStartAndCheckHandBackTheFailureOfDocker(t *testing.T) {
	steps := map[string]func(folder.Folder) error{
		"Start": func(f folder.Folder) error { return f.Start(t.Context(), author, 90*time.Minute) },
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
	if err := os.MkdirAll(f.Repo(), 0o750); err != nil {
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

// locked puts a file into the folder that the user of the test cannot delete. The test puts the rights back at
// its end.
func locked(t *testing.T, f folder.Folder) string {
	t.Helper()
	inner := filepath.Join(f.Repo(), "vendor")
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

func TestRemoveSaysWhenTheFolderCannotBeDeletedAndStartsNoContainerForIt(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root deletes every file itself")
	}
	f, machine, _ := open(t)
	locked(t, f)

	err := f.Remove(t.Context())

	if _, stat := os.Stat(f.Path); err == nil || stat != nil {
		t.Errorf("Remove = %v and the folder gives %v, want an error and the folder still there", err, stat)
	}
	// No folder of the machine is ever mounted into a container, not for deleting either.
	only(t, machine, "docker compose --project-name "+f.Name+" down --volumes --remove-orphans")
}
