package main

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"

	"github.com/agentic-software-engineers/mosaic/internal/command"
	"github.com/agentic-software-engineers/mosaic/internal/commandtest"
)

// call runs mosaic with the given words over an empty data folder and hands back what it wrote and its exit code.
func call(t *testing.T, args ...string) (out, errOut string, code int) {
	t.Helper()
	t.Setenv("MOSAIC_HOME", t.TempDir())
	t.Setenv("O3S_MARKER", "o3s-a-placeholder")
	var stdout, stderr bytes.Buffer
	code = run(args, &stdout, &stderr, &commandtest.Fake{})
	return stdout.String(), stderr.String(), code
}

func TestRunCarriesOutACommand(t *testing.T) {
	out, errOut, code := call(t, "stack", "list")

	if out != "plain\n" || errOut != "" || code != 0 {
		t.Errorf("mosaic stack list = %q, the error %q and the code %d, want the stack, no error and 0", out, errOut, code)
	}
}

func TestRunCalledAloneShowsTheGroups(t *testing.T) {
	out, errOut, code := call(t)

	if !strings.Contains(out, "stack ") || errOut != "" || code != 0 {
		t.Errorf("mosaic = %q, the error %q and the code %d, want the help with the group stack and 0", out, errOut, code)
	}
}

func TestRunShowsTheVersion(t *testing.T) {
	out, _, code := call(t, "--version")

	if out != "mosaic version dev\n" || code != 0 {
		t.Errorf("mosaic --version = %q and the code %d, want %q and 0", out, code, "mosaic version dev\n")
	}
}

func TestRunPrintsAnErrorOnceAndEndsWithOne(t *testing.T) {
	out, errOut, code := call(t, "stack", "lsit")

	if want := "✗ unknown command \"lsit\" for \"mosaic stack\"\n"; out != "" || errOut != want || code != 1 {
		t.Errorf("mosaic stack lsit = %q, the error %q and the code %d, want nothing, %q and 1", out, errOut, code, want)
	}
}

func TestRunShowsWhatAProgramThatFailedSaidLast(t *testing.T) {
	t.Setenv("MOSAIC_HOME", t.TempDir())
	t.Setenv("O3S_MARKER", "o3s-a-placeholder")
	// The machine of the test holds a sign-in of the agent, and no certificates of its own.
	t.Setenv("CLAUDE_CODE_OAUTH_TOKEN", "a-placeholder")
	t.Setenv("NODE_EXTRA_CA_CERTS", "")
	var stdout, stderr bytes.Buffer
	machine := &commandtest.Fake{}
	machine.On("gh api", commandtest.Print("12345\nshop-dev\nShop Developer\n"))
	machine.On("git -c credential.helper= -c credential.helper=!gh auth git-credential clone", func(_ context.Context, c command.Command) error {
		_, _ = c.Err.Write([]byte("remote: Not Found\nfatal: repository \x1b[31mnot found\n"))
		return command.Exit{Command: c.String(), Code: 128}
	})

	if added := run([]string{"project", "add", "shop", "--repo", "https://example.com/team/shop.git", "--host", "github", "--stack", "plain", "--agent", "claude"}, &stdout, &stderr, machine); added != 0 {
		t.Fatalf("mosaic project add = the code %d and the error %q, want the project added", added, stderr.String())
	}

	if entered := run([]string{"issue", "add", "shop", "--title", "Notes", "--description", "A page for notes.", "--branch", "feat/notes"}, &stdout, &stderr, machine); entered != 0 {
		t.Fatalf("mosaic issue add = the code %d and the error %q, want the issue entered", entered, stderr.String())
	}

	code := run([]string{"run", "shop", "001"}, &stdout, &stderr, machine)

	lines := strings.Split(strings.TrimRight(stderr.String(), "\n"), "\n")
	if code != 1 || len(lines) != 3 || !strings.HasPrefix(lines[0], "✗ Clone the repo: git ") || !strings.HasSuffix(lines[0], " ended with exit code 128") {
		t.Fatalf("mosaic run = the code %d and the error %q, want 1 and the failed step with two lines below it", code, stderr.String())
	}
	if lines[1] != "    remote: Not Found" || lines[2] != "    fatal: repository \\x1b[31mnot found" {
		t.Errorf("below the error stand %q and %q, want the last lines of git, set in, with the control character made visible", lines[1], lines[2])
	}
}

func TestRunRefusesEveryCommandOutsideACageOfO3S(t *testing.T) {
	home := t.TempDir() + "/mosaic"
	want := "✗ Mosaic is an extension of o3s and runs only in one of its cages: O3S_MARKER is not set\n"
	for _, args := range [][]string{
		{},
		{"stack", "list"},
		{"project", "list"},
		{"project", "add", "shop", "--repo", "https://example.com/team/shop.git", "--host", "github", "--stack", "plain", "--agent", "claude"},
		{"issue", "list", "shop"},
		{"run", "shop", "001"},
	} {
		t.Setenv("MOSAIC_HOME", home)
		t.Setenv("O3S_MARKER", "")
		var stdout, stderr bytes.Buffer
		machine := &commandtest.Fake{}

		code := run(args, &stdout, &stderr, machine)

		if stdout.String() != "" || stderr.String() != want || code != 1 || len(machine.Calls) != 0 {
			t.Errorf("mosaic %v = %q, the error %q and the code %d after the commands %q, want nothing, %q, 1 and no command",
				args, stdout.String(), stderr.String(), code, machine.Calls, want)
		}
	}
	if _, err := os.Stat(home); !os.IsNotExist(err) {
		t.Errorf("the data folder gives %v, want nothing written outside a cage", err)
	}
}

func TestRunShowsTheHelpAndTheVersionOutsideACageToo(t *testing.T) {
	for _, args := range [][]string{{"--help"}, {"--version"}, {"run", "--help"}, {"help", "issue"}} {
		t.Setenv("MOSAIC_HOME", t.TempDir())
		t.Setenv("O3S_MARKER", "")
		var stdout, stderr bytes.Buffer

		code := run(args, &stdout, &stderr, &commandtest.Fake{})

		if stdout.String() == "" || stderr.String() != "" || code != 0 {
			t.Errorf("mosaic %v = %q, the error %q and the code %d, want its text, no error and 0", args, stdout.String(), stderr.String(), code)
		}
	}
}

func TestRunRefusesADataFolderThatIsNoFullPath(t *testing.T) {
	t.Setenv("MOSAIC_HOME", "mosaic")
	var stdout, stderr bytes.Buffer

	code := run([]string{"stack", "list"}, &stdout, &stderr, &commandtest.Fake{})

	want := "✗ MOSAIC_HOME is a full path, from the root folder on: \"mosaic\"\n"
	if stdout.String() != "" || stderr.String() != want || code != 1 {
		t.Errorf("mosaic = %q, the error %q and the code %d, want nothing, %q and 1", stdout.String(), stderr.String(), code, want)
	}
}

func TestRunLeavesTheDataFolderAloneWhenNothingIsSaved(t *testing.T) {
	home := t.TempDir() + "/mosaic"
	t.Setenv("MOSAIC_HOME", home)
	t.Setenv("O3S_MARKER", "o3s-a-placeholder")
	var stdout, stderr bytes.Buffer

	code := run([]string{"stack", "list"}, &stdout, &stderr, &commandtest.Fake{})

	if _, err := os.Stat(home); code != 0 || !os.IsNotExist(err) {
		t.Errorf("mosaic stack list = the code %d and the data folder gives %v, want 0 and no folder", code, err)
	}
}

func TestRunMakesControlCharactersFromOutsideVisible(t *testing.T) {
	t.Setenv("MOSAIC_HOME", t.TempDir())
	t.Setenv("O3S_MARKER", "o3s-a-placeholder")
	var stdout, stderr bytes.Buffer
	steps := [][]string{
		{"project", "add", "shop", "--repo", "https://example.com/team/shop.git", "--host", "github", "--stack", "plain", "--agent", "claude"},
		{"issue", "add", "shop", "--title", "Evil\x1b[2Jtitle", "--description", "A page for notes.", "--branch", "feat/notes"},
	}
	for _, step := range steps {
		if code := run(step, &stdout, &stderr, &commandtest.Fake{}); code != 0 {
			t.Fatalf("mosaic %v = the code %d and the error %q", step, code, stderr.String())
		}
	}
	stdout.Reset()

	listed := run([]string{"issue", "list", "shop"}, &stdout, &stderr, &commandtest.Fake{})
	missing := run([]string{"issue", "show", "shop\x1b[2J", "001"}, &stdout, &stderr, &commandtest.Fake{})

	if want := "001  entered  Evil\\x1b[2Jtitle\n"; listed != 0 || stdout.String() != want {
		t.Errorf("mosaic issue list = %q and the code %d, want %q and 0", stdout.String(), listed, want)
	}
	if missing != 1 || strings.Contains(stderr.String(), "\x1b") {
		t.Errorf("mosaic issue show = the error %q and the code %d, want an error without an escape character and 1", stderr.String(), missing)
	}
}
