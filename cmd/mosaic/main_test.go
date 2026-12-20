package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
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
	code = execute(args, &stdout, &stderr, &commandtest.Fake{})
	return stdout.String(), stderr.String(), code
}

func TestExecuteCarriesOutACommand(t *testing.T) {
	out, errOut, code := call(t, "stack", "list")

	if out != "plain\n" || errOut != "" || code != 0 {
		t.Errorf("mosaic stack list = %q, the error %q and the code %d, want the stack, no error and 0", out, errOut, code)
	}
}

func TestExecuteCalledAloneShowsTheGroups(t *testing.T) {
	out, errOut, code := call(t)

	if !strings.Contains(out, "stack ") || errOut != "" || code != 0 {
		t.Errorf("mosaic = %q, the error %q and the code %d, want the help with the group stack and 0", out, errOut, code)
	}
}

func TestExecuteShowsTheVersion(t *testing.T) {
	out, _, code := call(t, "--version")

	if out != "mosaic version dev\n" || code != 0 {
		t.Errorf("mosaic --version = %q and the code %d, want %q and 0", out, code, "mosaic version dev\n")
	}
}

func TestExecutePrintsAnErrorOnceAndEndsWithTheCodeOfItsKind(t *testing.T) {
	out, errOut, code := call(t, "stack", "lsit")

	want := "✗ wrong use of the command: mosaic stack has no command \"lsit\" (its commands: list)\n"
	if out != "" || errOut != want || code != 2 {
		t.Errorf("mosaic stack lsit = %q, the error %q and the code %d, want nothing, %q and 2", out, errOut, code, want)
	}
}

func TestExecuteEndsWithOneCodeForEveryKindOfError(t *testing.T) {
	t.Setenv("MOSAIC_HOME", t.TempDir())
	t.Setenv("O3S_MARKER", "o3s-a-placeholder")
	t.Setenv("CLAUDE_CODE_OAUTH_TOKEN", "")
	t.Setenv("ANTHROPIC_API_KEY", "")
	shop := []string{"project", "add", "shop", "--repo", "https://example.com/team/shop.git", "--host", "github", "--stack", "plain", "--agent", "claude"}
	steps := []struct {
		name string
		args []string
		want int
	}{
		{"a command that does its work", shop, 0},
		{"a value that breaks a rule", []string{"issue", "add", "shop", "--title", "Notes", "--description", "x", "--branch", "main"}, 2},
		{"a command called another way than it is used", []string{"issue", "list"}, 2},
		{"a project Mosaic does not hold", []string{"issue", "list", "blog"}, 3},
		{"a project that is there already", shop, 4},
		{"an issue the project does not hold", []string{"run", "shop", "001"}, 3},
		{"another command that does its work", []string{"issue", "add", "shop", "--title", "Notes", "--description", "x", "--branch", "feat/notes"}, 0},
		{"a machine without a sign-in of the agent", []string{"run", "shop", "001"}, 7},
	}
	for _, step := range steps {
		var stdout, stderr bytes.Buffer

		code := execute(step.args, &stdout, &stderr, &commandtest.Fake{})

		if code != step.want || (code == 0) != (stderr.Len() == 0) {
			t.Errorf("%s: mosaic %v = the code %d and the error %q, want the code %d", step.name, step.args, code, stderr.String(), step.want)
		}
	}
}

func TestTheHelpOfTheProgramSaysWhatItsExitCodesStandFor(t *testing.T) {
	out, _, code := call(t, "--help")

	if code != 0 || !strings.Contains(out, "Exit codes:\n  0  the command did its work\n") || !strings.Contains(out, "\n  7  something Mosaic needs on this machine is not ready\n") {
		t.Errorf("mosaic --help = %q and the code %d, want the exit codes from 0 to 7 in it", out, code)
	}
}

func TestExecuteShowsWhatAProgramThatFailedSaidLast(t *testing.T) {
	t.Setenv("MOSAIC_HOME", t.TempDir())
	t.Setenv("O3S_MARKER", "o3s-a-placeholder")
	// The machine of the test holds a sign-in of the agent, and no certificates of its own.
	t.Setenv("CLAUDE_CODE_OAUTH_TOKEN", "a-placeholder")
	t.Setenv("NODE_EXTRA_CA_CERTS", "")
	var stdout, stderr bytes.Buffer
	machine := &commandtest.Fake{}
	machine.On("gh api", commandtest.Print(commandtest.Account))
	machine.On("git -c credential.helper= -c credential.helper=!gh auth git-credential clone", func(_ context.Context, c command.Command) error {
		_, _ = c.Err.Write([]byte("remote: Not Found\nfatal: repository \x1b[31mnot found\n"))
		return command.Exit{Program: c.Name, Code: 128}
	})

	if added := execute([]string{"project", "add", "shop", "--repo", "https://example.com/team/shop.git", "--host", "github", "--stack", "plain", "--agent", "claude"}, &stdout, &stderr, machine); added != 0 {
		t.Fatalf("mosaic project add = the code %d and the error %q, want the project added", added, stderr.String())
	}

	if entered := execute([]string{"issue", "add", "shop", "--title", "Notes", "--description", "A page for notes.", "--branch", "feat/notes"}, &stdout, &stderr, machine); entered != 0 {
		t.Fatalf("mosaic issue add = the code %d and the error %q, want the issue entered", entered, stderr.String())
	}

	code := execute([]string{"run", "shop", "001"}, &stdout, &stderr, machine)

	lines := strings.Split(strings.TrimRight(stderr.String(), "\n"), "\n")
	if code != 1 || len(lines) != 3 || lines[0] != "✗ Clone the repo: git ended with exit code 128" {
		t.Fatalf("mosaic run = the code %d and the error %q, want 1 and the failed step with two lines below it", code, stderr.String())
	}
	if lines[1] != "    remote: Not Found" || lines[2] != "    fatal: repository \\x1b[31mnot found" {
		t.Errorf("below the error stand %q and %q, want the last lines of git, set in, with the control character made visible", lines[1], lines[2])
	}
}

func TestReportPrintsEveryErrorOfSeveralInALineOfItsOwn(t *testing.T) {
	var errOut bytes.Buffer
	clone := fmt.Errorf("Clone the repo: %w", command.Exit{Program: "git", Code: 128, Said: "fatal: repository not found"})
	stop := fmt.Errorf("Stop the services: %w", command.Exit{Program: "docker", Code: 1, Said: "Cannot connect to the Docker daemon"})

	report(&errOut, errors.Join(errors.Join(clone, stop), nil))

	want := "✗ Clone the repo: git ended with exit code 128\n" +
		"    fatal: repository not found\n" +
		"✗ Stop the services: docker ended with exit code 1\n" +
		"    Cannot connect to the Docker daemon\n"
	if errOut.String() != want {
		t.Errorf("report printed\n%s\nwant\n%s", errOut.String(), want)
	}
}

func TestExecuteRefusesEveryCallOutsideACageOfO3S(t *testing.T) {
	home := t.TempDir() + "/mosaic"
	want := "✗ Mosaic is an extension of o3s: start it in a cage of o3s\n"
	for _, args := range [][]string{
		{},
		{"--help"},
		{"--version"},
		{"help", "issue"},
		{"run", "--help"},
		{"project"},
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

		code := execute(args, &stdout, &stderr, machine)

		if stdout.String() != "" || stderr.String() != want || code != 7 || len(machine.Calls) != 0 {
			t.Errorf("mosaic %v = %q, the error %q and the code %d after the commands %q, want nothing, %q, 7 and no command",
				args, stdout.String(), stderr.String(), code, machine.Calls, want)
		}
	}
	if _, err := os.Stat(home); !os.IsNotExist(err) {
		t.Errorf("the data folder gives %v, want nothing written outside a cage", err)
	}
}

func TestExecuteNamesTheCageBeforeADataFolderThatIsNoFullPath(t *testing.T) {
	t.Setenv("MOSAIC_HOME", "mosaic")
	t.Setenv("O3S_MARKER", "")
	var stdout, stderr bytes.Buffer

	code := execute([]string{"stack", "list"}, &stdout, &stderr, &commandtest.Fake{})

	if !strings.HasPrefix(stderr.String(), "✗ Mosaic is an extension of o3s") || code != 7 {
		t.Errorf("mosaic = the error %q and the code %d, want the missing cage named first, with 7", stderr.String(), code)
	}
}

func TestExecuteShowsTheHelpAndTheVersionInACage(t *testing.T) {
	for _, args := range [][]string{{}, {"--help"}, {"--version"}, {"project"}, {"run", "--help"}, {"help", "issue"}} {
		t.Setenv("MOSAIC_HOME", t.TempDir())
		t.Setenv("O3S_MARKER", "o3s-a-placeholder")
		var stdout, stderr bytes.Buffer

		code := execute(args, &stdout, &stderr, &commandtest.Fake{})

		if stdout.String() == "" || stderr.String() != "" || code != 0 {
			t.Errorf("mosaic %v = %q, the error %q and the code %d, want its text, no error and 0", args, stdout.String(), stderr.String(), code)
		}
	}
}

func TestExecuteRefusesADataFolderThatIsNoFullPath(t *testing.T) {
	t.Setenv("MOSAIC_HOME", "mosaic")
	t.Setenv("O3S_MARKER", "o3s-a-placeholder")
	var stdout, stderr bytes.Buffer

	code := execute([]string{"stack", "list"}, &stdout, &stderr, &commandtest.Fake{})

	want := "✗ MOSAIC_HOME is a full path, from the root folder on: \"mosaic\"\n"
	if stdout.String() != "" || stderr.String() != want || code != 2 {
		t.Errorf("mosaic = %q, the error %q and the code %d, want nothing, %q and 2", stdout.String(), stderr.String(), code, want)
	}
}

func TestExecuteLeavesTheDataFolderAloneWhenNothingIsSaved(t *testing.T) {
	home := t.TempDir() + "/mosaic"
	t.Setenv("MOSAIC_HOME", home)
	t.Setenv("O3S_MARKER", "o3s-a-placeholder")
	var stdout, stderr bytes.Buffer

	code := execute([]string{"stack", "list"}, &stdout, &stderr, &commandtest.Fake{})

	if _, err := os.Stat(home); code != 0 || !os.IsNotExist(err) {
		t.Errorf("mosaic stack list = the code %d and the data folder gives %v, want 0 and no folder", code, err)
	}
}

func TestExecuteMakesControlCharactersFromOutsideVisible(t *testing.T) {
	t.Setenv("MOSAIC_HOME", t.TempDir())
	t.Setenv("O3S_MARKER", "o3s-a-placeholder")
	var stdout, stderr bytes.Buffer
	steps := [][]string{
		{"project", "add", "shop", "--repo", "https://example.com/team/shop.git", "--host", "github", "--stack", "plain", "--agent", "claude"},
		{"issue", "add", "shop", "--title", "Evil\x1b[2Jtitle", "--description", "A page for notes.", "--branch", "feat/notes"},
	}
	for _, step := range steps {
		if code := execute(step, &stdout, &stderr, &commandtest.Fake{}); code != 0 {
			t.Fatalf("mosaic %v = the code %d and the error %q", step, code, stderr.String())
		}
	}
	stdout.Reset()

	listed := execute([]string{"issue", "list", "shop"}, &stdout, &stderr, &commandtest.Fake{})
	missing := execute([]string{"issue", "show", "shop\x1b[2J", "001"}, &stdout, &stderr, &commandtest.Fake{})

	if want := "001  entered  Evil\\x1b[2Jtitle\n"; listed != 0 || stdout.String() != want {
		t.Errorf("mosaic issue list = %q and the code %d, want %q and 0", stdout.String(), listed, want)
	}
	if missing != 2 || strings.Contains(stderr.String(), "\x1b") {
		t.Errorf("mosaic issue show = the error %q and the code %d, want an error without an escape character and 2", stderr.String(), missing)
	}
}
