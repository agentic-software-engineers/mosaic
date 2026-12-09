package projectcmd_test

import (
	"bytes"
	"errors"
	"reflect"
	"testing"

	"github.com/agentic-software-engineers/mosaic/internal/cli"
	"github.com/agentic-software-engineers/mosaic/internal/cli/projectcmd"
	"github.com/agentic-software-engineers/mosaic/internal/fault"
	"github.com/agentic-software-engineers/mosaic/internal/project"
	"github.com/agentic-software-engineers/mosaic/internal/stack"
	"github.com/agentic-software-engineers/mosaic/internal/store"
)

// call runs mosaic project with the given words over the given store and hands back what it wrote.
func call(s *store.Store, args ...string) (string, error) {
	var out bytes.Buffer
	group := projectcmd.New(&cli.App{Out: &out, Store: s})
	group.SilenceErrors = true
	group.SilenceUsage = true
	group.SetArgs(args)
	err := group.Execute()
	return out.String(), err
}

// shop are the words that add the project shop.
func shop(more ...string) []string {
	return append([]string{"add", "shop", "--repo", "git@example.com:team/shop.git", "--stack", "laravel-php"}, more...)
}

func TestAddTakesAProjectWithTheDefaultsOfItsStack(t *testing.T) {
	s := store.Open(t.TempDir())

	out, err := call(s, shop()...)

	want := project.Project{
		Name:    "shop",
		Repo:    "git@example.com:team/shop.git",
		Stack:   "laravel-php",
		Options: map[string]string{"kit": "react"},
	}
	got, read := project.Read(s, "shop")
	if err != nil || out != "✓ shop is added (laravel-php, kit react)\n" {
		t.Errorf("project add = %q, %v, want the project named as added", out, err)
	}
	if read != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Read = %+v, %v, want %+v", got, read, want)
	}
}

func TestAddKeepsAGivenOption(t *testing.T) {
	s := store.Open(t.TempDir())

	out, err := call(s, shop("--option", "kit=blank")...)

	got, _ := project.Read(s, "shop")
	if err != nil || out != "✓ shop is added (laravel-php, kit blank)\n" || got.Options["kit"] != "blank" {
		t.Errorf("project add = %q, %v with the kit %q, want the kit blank", out, err, got.Options["kit"])
	}
}

func TestAddRefusesWhatIsWrongAndWritesNothing(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want error
	}{
		{"a stack Mosaic does not have", []string{"add", "shop", "--repo", "git@example.com:team/shop.git", "--stack", "rust"}, stack.ErrNoStack},
		{"an option the stack does not have", shop("--option", "kitt=react"), stack.ErrOption},
		{"a value the option does not take", shop("--option", "kit=--force"), stack.ErrValue},
		{"an option without a value", shop("--option", "kit"), projectcmd.ErrOption},
		{"an option given twice", shop("--option", "kit=react", "--option", "kit=blank"), projectcmd.ErrOption},
		{"a name that cannot name a folder", []string{"add", "../shop", "--repo", "git@example.com:team/shop.git", "--stack", "laravel-php"}, project.ErrName},
		{"a repo that starts with a hyphen", []string{"add", "shop", "--repo", "--upload-pack=x", "--stack", "laravel-php"}, project.ErrRepo},
	}
	for _, c := range cases {
		s := store.Open(t.TempDir())

		out, err := call(s, c.args...)

		if projects, _ := project.List(s); !errors.Is(err, c.want) || out != "" || len(projects) != 0 {
			t.Errorf("%s: project add = %q, %v with %d projects, want %v and nothing written", c.name, out, err, len(projects), c.want)
		}
	}
}

func TestAddNeedsItsNameItsRepoAndItsStack(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"no name", []string{"add", "--repo", "git@example.com:team/shop.git", "--stack", "laravel-php"}, "accepts 1 arg(s), received 0"},
		{"two names", shop("blog"), "accepts 1 arg(s), received 2"},
		{"no repo", []string{"add", "shop", "--stack", "laravel-php"}, `required flag(s) "repo" not set`},
		{"no repo and no stack", []string{"add", "shop"}, `required flag(s) "repo", "stack" not set`},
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

func TestAddNeverWritesOverAProject(t *testing.T) {
	s := store.Open(t.TempDir())
	if _, err := call(s, shop()...); err != nil {
		t.Fatalf("project add = %v", err)
	}

	_, err := call(s, shop("--option", "kit=blank")...)

	got, _ := project.Read(s, "shop")
	if !errors.Is(err, project.ErrExists) || got.Options["kit"] != "react" {
		t.Errorf("project add = %v with the kit %q, want %v and the kit react as before", err, got.Options["kit"], project.ErrExists)
	}
}

func TestAnOptionOfTheWrongFormIsOfTheKindInvalid(t *testing.T) {
	if !errors.Is(projectcmd.ErrOption, fault.ErrInvalid) {
		t.Errorf("%q is not of the kind %q", projectcmd.ErrOption, fault.ErrInvalid)
	}
}
