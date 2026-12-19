package project

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/agentic-software-engineers/mosaic/internal/cli"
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
	if want := "✓ shop is added\n"; err != nil || out != want {
		t.Errorf("project add = %q, %v, want %q", out, err, want)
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

func TestAddStartsNoProgramAndMakesNoFolderOfWork(t *testing.T) {
	root := t.TempDir()
	machine := &commandtest.Fake{}

	_, err := callOn(machine, store.Open(root), shop()...)

	// The repo is not asked for and nothing is opened: what is wrong with a project shows in its first run.
	if err != nil || len(machine.Calls) != 0 {
		t.Errorf("project add = %v after the commands %q, want no program started", err, machine.Calls)
	}
	for _, name := range []string{"work", "logs"} {
		if _, err := os.Stat(filepath.Join(root, name)); !os.IsNotExist(err) {
			t.Errorf("the folder %s gives %v, want none made", name, err)
		}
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
