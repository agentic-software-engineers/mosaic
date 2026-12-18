package project

import (
	"bytes"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/agentic-software-engineers/mosaic/internal/cli"
	"github.com/agentic-software-engineers/mosaic/internal/command"
	"github.com/agentic-software-engineers/mosaic/internal/commandtest"
	"github.com/agentic-software-engineers/mosaic/internal/fault"
	"github.com/agentic-software-engineers/mosaic/internal/project"
	"github.com/agentic-software-engineers/mosaic/internal/stack"
	"github.com/agentic-software-engineers/mosaic/internal/store"
)

// call runs mosaic project with the given words over the given store and hands back what it wrote. The programs
// of the machine are stood in for, and every one of them succeeds.
func call(s *store.Store, args ...string) (string, error) {
	return callOn(&commandtest.Fake{}, s, args...)
}

// callOn is call on the given stand-in for the programs of the machine.
func callOn(machine *commandtest.Fake, s *store.Store, args ...string) (string, error) {
	var out bytes.Buffer
	group := New(&cli.App{Out: &out, Store: s, Runner: machine})
	group.SilenceErrors = true
	group.SilenceUsage = true
	group.SetArgs(args)
	err := group.Execute()
	return out.String(), err
}

// shop are the words that add the project shop.
func shop(more ...string) []string {
	return append([]string{"add", "shop", "--repo", "https://example.com/team/shop.git", "--host", "github", "--stack", "plain", "--agent", "claude"}, more...)
}

func TestAddTakesAProject(t *testing.T) {
	s := store.Open(t.TempDir())

	out, err := call(s, shop()...)

	want := project.Project{
		Name:  "shop",
		Repo:  "https://example.com/team/shop.git",
		Host:  "github",
		Stack: "plain",
		Agent: "claude",
	}
	got, read := project.Read(s, "shop")
	if err != nil || !strings.HasPrefix(out, "Adding shop (plain)\n") || !strings.HasSuffix(out, "\n✓ shop is added\n") {
		t.Errorf("project add = %q, %v, want the adding said from its start to its end", out, err)
	}
	if read != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Read = %+v, %v, want %+v", got, read, want)
	}
}

func TestAddRefusesWhatIsWrongAndWritesNothing(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want error
	}{
		{"a stack Mosaic does not have", []string{"add", "shop", "--repo", "https://example.com/team/shop.git", "--host", "github", "--stack", "rust", "--agent", "claude"}, stack.ErrNoStack},
		{"a host Mosaic has no way to", []string{"add", "shop", "--repo", "https://example.com/team/shop.git", "--host", "gitlab", "--stack", "plain", "--agent", "claude"}, project.ErrHost},
		{"an agent Mosaic has no way to", []string{"add", "shop", "--repo", "https://example.com/team/shop.git", "--host", "github", "--stack", "plain", "--agent", "codex"}, project.ErrAgent},
		{"an agent as free text", []string{"add", "shop", "--repo", "https://example.com/team/shop.git", "--host", "github", "--stack", "plain", "--agent", "the best one"}, project.ErrAgent},
		{"a host as free text", []string{"add", "shop", "--repo", "https://example.com/team/shop.git", "--host", "my own server", "--stack", "plain", "--agent", "claude"}, project.ErrHost},
		{"an option the stack does not have", shop("--option", "kit=react"), stack.ErrOption},
		{"an option without a value", shop("--option", "kit"), ErrOption},
		{"an option given twice", shop("--option", "kit=react", "--option", "kit=blank"), ErrOption},
		{"a name that cannot name a folder", []string{"add", "../shop", "--repo", "https://example.com/team/shop.git", "--host", "github", "--stack", "plain", "--agent", "claude"}, project.ErrName},
		{"a repo that starts with a hyphen", []string{"add", "shop", "--repo", "--upload-pack=x", "--host", "github", "--stack", "plain", "--agent", "claude"}, project.ErrRepo},
	}
	for _, c := range cases {
		s := store.Open(t.TempDir())

		out, err := call(s, c.args...)

		if projects, _ := project.List(s); !errors.Is(err, c.want) || out != "" || len(projects) != 0 {
			t.Errorf("%s: project add = %q, %v with %d projects, want %v and nothing written", c.name, out, err, len(projects), c.want)
		}
	}
}

func TestAddNeedsItsNameItsRepoItsHostItsStackAndItsAgent(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"no name", []string{"add", "--repo", "https://example.com/team/shop.git", "--host", "github", "--stack", "plain", "--agent", "claude"}, "accepts 1 arg(s), received 0"},
		{"two names", shop("blog"), "accepts 1 arg(s), received 2"},
		{"no repo", []string{"add", "shop", "--host", "github", "--stack", "plain", "--agent", "claude"}, `required flag(s) "repo" not set`},
		{"no host", []string{"add", "shop", "--repo", "https://example.com/team/shop.git", "--stack", "plain", "--agent", "claude"}, `required flag(s) "host" not set`},
		{"no agent", []string{"add", "shop", "--repo", "https://example.com/team/shop.git", "--host", "github", "--stack", "plain"}, `required flag(s) "agent" not set`},
		{"nothing but the name", []string{"add", "shop"}, `required flag(s) "agent", "host", "repo", "stack" not set`},
		{"a switch the command does not have", shop("--kit", "blank"), "unknown flag: --kit"},
	}
	for _, c := range cases {
		s := store.Open(t.TempDir())

		_, err := call(s, c.args...)

		if projects, _ := project.List(s); err == nil || err.Error() != c.want || len(projects) != 0 {
			t.Errorf("%s: project add = %v with %d projects, want %q and nothing written", c.name, err, len(projects), c.want)
		}
	}
}

func TestAddOpensTheProjectOnTheMachineBeforeItSavesIt(t *testing.T) {
	s := store.Open(t.TempDir())
	machine := &commandtest.Fake{}

	_, err := callOn(machine, s, shop()...)

	if err != nil || len(machine.Calls) == 0 {
		t.Fatalf("project add = %v after the commands %q, want the project opened on the machine", err, machine.Calls)
	}
	first, last := machine.Calls[0], machine.Calls[len(machine.Calls)-1]
	if !strings.HasPrefix(first, "docker image inspect ") || !strings.HasSuffix(last, "down --volumes --remove-orphans") {
		t.Errorf("the commands went from %q to %q, want them from the question for the image to the removal of the folder", first, last)
	}
}

func TestAddSavesNoProjectThatCouldNotBeOpened(t *testing.T) {
	s := store.Open(t.TempDir())
	machine := &commandtest.Fake{}
	machine.On("git", commandtest.Fail(128))

	out, err := callOn(machine, s, shop()...)

	_, held := project.Read(s, "shop")
	if command.Code(err) != 128 || !strings.HasPrefix(err.Error(), "Clone the repo: ") || !errors.Is(held, project.ErrNoProject) {
		t.Errorf("project add = %v with the project %v, want the clone named with the exit code 128 and no project saved", err, held)
	}
	if strings.Contains(out, "✓") {
		t.Errorf("project add said %q, want no success said", out)
	}
}

func TestAddNeverWritesOverAProject(t *testing.T) {
	s := store.Open(t.TempDir())
	if _, err := call(s, shop()...); err != nil {
		t.Fatalf("project add = %v", err)
	}

	_, err := call(s, "add", "shop", "--repo", "https://example.com/team/blog.git", "--host", "github", "--stack", "plain", "--agent", "claude")

	got, _ := project.Read(s, "shop")
	if want := "https://example.com/team/shop.git"; !errors.Is(err, project.ErrExists) || got.Repo != want {
		t.Errorf("project add = %v with the repo %q, want %v and the repo %q as before", err, got.Repo, project.ErrExists, want)
	}
}

func TestAnOptionOfTheWrongFormIsOfTheKindInvalid(t *testing.T) {
	if !errors.Is(ErrOption, fault.ErrInvalid) {
		t.Errorf("%q is not of the kind %q", ErrOption, fault.ErrInvalid)
	}
}
