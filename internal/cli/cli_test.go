package cli_test

import (
	"bytes"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/agentic-software-engineers/mosaic/internal/cli"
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

	if want := `unknown command "lsit" for "project"`; err == nil || err.Error() != want {
		t.Errorf("Execute = %v, want %q", err, want)
	}
}
