package cli_test

import (
	"bytes"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/agentic-software-engineers/mosaic/internal/cli"
	"github.com/agentic-software-engineers/mosaic/internal/command"
	"github.com/agentic-software-engineers/mosaic/internal/fault"
)

func TestHomeIsTheSharedDataFolderOfTheUser(t *testing.T) {
	user := t.TempDir()
	t.Setenv("HOME", user)
	t.Setenv("MOSAIC_HOME", "")

	home, err := cli.Home()

	if want := filepath.Join(user, ".local", "share", "mosaic"); err != nil || home != want {
		t.Errorf("Home = %q, %v, want %q", home, err, want)
	}
}

func TestHomeIsTheFolderMosaicHomeNames(t *testing.T) {
	t.Setenv("MOSAIC_HOME", "/data/./mosaic/")

	home, err := cli.Home()

	if err != nil || home != "/data/mosaic" {
		t.Errorf("Home = %q, %v, want %q", home, err, "/data/mosaic")
	}
}

func TestHomeRefusesAFolderThatIsNoFullPath(t *testing.T) {
	for _, folder := range []string{"mosaic", "./mosaic", "../mosaic", "~/mosaic"} {
		t.Setenv("MOSAIC_HOME", folder)

		home, err := cli.Home()

		if !errors.Is(err, cli.ErrHome) || !errors.Is(err, fault.ErrInvalid) || home != "" {
			t.Errorf("folder %q: Home = %q, %v, want %v and no folder", folder, home, err, cli.ErrHome)
		}
	}
}

// projects is a group with one command, list, that writes into the given buffer.
func projects(out *bytes.Buffer) *cobra.Command {
	group := cli.Group("project", "Manage the projects")
	group.AddCommand(&cobra.Command{Use: "list", Short: "List the projects", Run: func(*cobra.Command, []string) {
		out.WriteString("shop\n")
	}})
	group.SetOut(out)
	group.SetErr(out)
	return group
}

func TestCheckCageTakesAMachineThatHoldsThePlaceholderOfO3S(t *testing.T) {
	cage := &cli.App{Getenv: func(name string) string { return map[string]string{"O3S_MARKER": "o3s-a-placeholder"}[name] }}

	if err := cage.CheckCage(); err != nil {
		t.Errorf("CheckCage = %v, want the cage taken", err)
	}
}

func TestCheckCageRefusesAMachineThatIsNoCageOfO3S(t *testing.T) {
	asked := []string{}
	other := &cli.App{Getenv: func(name string) string {
		asked = append(asked, name)
		return ""
	}}

	err := other.CheckCage()

	want := "Mosaic is an extension of o3s: start it in a cage of o3s"
	if !errors.Is(err, cli.ErrNoCage) || !errors.Is(err, fault.ErrUnavailable) || err.Error() != want {
		t.Errorf("CheckCage = %v, want %q, of the kind %v", err, want, fault.ErrUnavailable)
	}
	if len(asked) != 1 || asked[0] != "O3S_MARKER" {
		t.Errorf("the variables asked for were %q, want the one of o3s and no other", asked)
	}
}

// listing is a command that takes one value and has two switches, as the tests of a wrong use call it.
func listing() *cobra.Command {
	cmd := &cobra.Command{
		Use:  "list <project>",
		Args: cli.Values(1),
		RunE: func(cmd *cobra.Command, _ []string) error { return cli.Needs(cmd, "title", "branch") },
	}
	cmd.Flags().String("title", "", "")
	cmd.Flags().String("branch", "", "")
	cmd.SetFlagErrorFunc(cli.FlagError)
	cmd.SilenceErrors = true
	cmd.SilenceUsage = true
	return cmd
}

func TestEveryWrongUseOfACommandHasOneFormAndSaysHowItIsCalled(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"no value", nil, "wrong use of the command: it takes 1 value and got 0 (usage: list <project>)"},
		{"a value too many", []string{"shop", "blog"}, "wrong use of the command: it takes 1 value and got 2 (usage: list <project>)"},
		{"no switch", []string{"shop"}, "wrong use of the command: it needs --title, --branch (usage: list <project>)"},
		{"one switch of two", []string{"shop", "--title", "Notes"}, "wrong use of the command: it needs --branch (usage: list <project>)"},
		{"a switch the command does not have", []string{"shop", "--kit", "x"}, "wrong use of the command: unknown flag: --kit (usage: list <project>)"},
	}
	for _, c := range cases {
		cmd := listing()
		cmd.SetArgs(c.args)

		err := cmd.Execute()

		if !errors.Is(err, cli.ErrUsage) || !errors.Is(err, fault.ErrInvalid) || err.Error() != c.want {
			t.Errorf("%s: Execute = %v, want %q, of the kind %v", c.name, err, c.want, fault.ErrInvalid)
		}
	}
}

func TestACommandThatIsUsedRightIsTaken(t *testing.T) {
	cmd := listing()
	cmd.SetArgs([]string{"shop", "--title", "", "--branch", "feat/notes"})

	// A switch that is given counts, also with an empty value: the block behind it checks the value.
	if err := cmd.Execute(); err != nil {
		t.Errorf("Execute = %v, want the command taken", err)
	}
}

func TestExitCodeIsTheCodeOfTheKindOfAnError(t *testing.T) {
	cases := []struct {
		err  error
		want int
	}{
		{nil, 0},
		{errors.New("the disk is full"), 1},
		{fault.Failed("the repo is empty"), 1},
		{command.Exit{Command: "git clone", Code: 128}, 1},
		{fault.Invalid("a value breaks a rule"), 2},
		{cli.ErrUsage, 2},
		{fault.NotExist("no such project"), 3},
		{fault.Exists("a project of this name exists"), 4},
		{fault.TooLarge("the document is too large"), 5},
		{fault.Busy("the project is being worked on"), 6},
		{fault.Unavailable("Docker does not answer"), 7},
		{cli.ErrNoCage, 7},
		// The kind is found through what an error is wrapped in.
		{fmt.Errorf("Clone the repo: %w", fault.NotExist("no such branch")), 3},
	}
	for _, c := range cases {
		if got := cli.ExitCode(c.err); got != c.want {
			t.Errorf("ExitCode(%v) = %d, want %d", c.err, got, c.want)
		}
	}
	// The help names every code the program gives.
	help := cli.ExitCodes
	for _, code := range []string{"0", "1", "2", "3", "4", "5", "6", "7"} {
		if !strings.Contains(help, "\n  "+code+"  ") {
			t.Errorf("the text of the exit codes lacks the code %s", code)
		}
	}
}

func TestGroupCalledAloneShowsItsCommands(t *testing.T) {
	var out bytes.Buffer
	group := projects(&out)
	group.SetArgs(nil)

	err := group.Execute()

	if err != nil || !strings.Contains(out.String(), "List the projects") {
		t.Errorf("Execute = %v with the output %q, want the help with the command list", err, out.String())
	}
}

func TestGroupRunsACommandItHolds(t *testing.T) {
	var out bytes.Buffer
	group := projects(&out)
	group.SetArgs([]string{"list"})

	err := group.Execute()

	if err != nil || out.String() != "shop\n" {
		t.Errorf("Execute = %v with the output %q, want %q", err, out.String(), "shop\n")
	}
}

func TestGroupRefusesACommandItDoesNotHold(t *testing.T) {
	var out bytes.Buffer
	group := projects(&out)
	group.SetArgs([]string{"lsit"})

	err := group.Execute()

	want := `wrong use of the command: project has no command "lsit" (its commands: list)`
	if !errors.Is(err, cli.ErrUsage) || !strings.HasPrefix(err.Error(), `wrong use of the command: project has no command "lsit" (its commands: `) || !strings.Contains(err.Error(), "list") {
		t.Errorf("Execute = %v, want %q", err, want)
	}
}
