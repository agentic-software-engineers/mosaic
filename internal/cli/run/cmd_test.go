package run

import (
	"bytes"
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/agentic-software-engineers/mosaic/internal/cli"
	"github.com/agentic-software-engineers/mosaic/internal/command"
	"github.com/agentic-software-engineers/mosaic/internal/commandtest"
	"github.com/agentic-software-engineers/mosaic/internal/issue"
	"github.com/agentic-software-engineers/mosaic/internal/project"
	"github.com/agentic-software-engineers/mosaic/internal/store"
)

// held is a store that holds the project shop with the issue 001.
func held(t *testing.T) *store.Store {
	t.Helper()
	s := store.Open(t.TempDir())
	shop := project.Project{Name: "shop", Repo: "https://example.com/team/shop.git", Host: "github", Stack: "plain", Agent: "claude"}
	if err := project.Add(s, shop); err != nil {
		t.Fatalf("project.Add = %v", err)
	}
	if _, err := issue.Add(s, "shop", "Notes", "A page for notes.", "feat/notes"); err != nil {
		t.Fatalf("issue.Add = %v", err)
	}
	return s
}

// signedIn is a stand-in for the programs of the machine as a run needs them: the Git host names the account of
// its sign-in and the address of the pull request it opens, and Git names the commit of the repo and writes the
// bundles it packs.
func signedIn() *commandtest.Fake {
	machine := &commandtest.Fake{}
	machine.On("gh api", commandtest.Print("12345\nshop-dev\nShop Developer\n"))
	machine.On("gh pr create", commandtest.Print("https://example.com/team/shop/pull/7\n"))
	machine.On("git rev-parse --verify HEAD", commandtest.Print("0123456789abcdef0123456789abcdef01234567\n"))
	machine.On("git bundle create", func(_ context.Context, c command.Command) error {
		return os.WriteFile(c.Args[3], []byte("the commits of the branch"), 0o600)
	})
	return machine
}

// call runs mosaic run with the given words over the given store, on the given stand-in for the programs of the
// machine, and hands back what it wrote.
func call(machine *commandtest.Fake, s *store.Store, args ...string) (string, error) {
	var out bytes.Buffer
	// The machine holds a sign-in of the agent, and no certificates of its own.
	getenv := func(name string) string { return map[string]string{"CLAUDE_CODE_OAUTH_TOKEN": "a-placeholder"}[name] }
	cmd := New(&cli.App{Out: &out, Store: s, Runner: machine, Getenv: getenv})
	cmd.SilenceErrors = true
	cmd.SilenceUsage = true
	cmd.SetArgs(args)
	err := cmd.Execute()
	return out.String(), err
}

func TestRunOpensTheProjectOnTheMachineAndTakesItAway(t *testing.T) {
	machine := signedIn()

	out, err := call(machine, held(t), "shop", "001")

	if err != nil || !strings.HasPrefix(out, "Running issue 001 of shop (plain)\n") || !strings.HasSuffix(out, "\n✓ Issue 001 of shop is built: https://example.com/team/shop/pull/7\n") {
		t.Fatalf("mosaic run = %q, %v, want the run said from its start to its end", out, err)
	}
	first, last := machine.Calls[0], machine.Calls[len(machine.Calls)-1]
	if !strings.HasPrefix(first, "gh api ") || !strings.HasSuffix(last, "down --volumes --remove-orphans") {
		t.Errorf("the commands went from %q to %q, want them from the question for the account to the removal of the folder", first, last)
	}
}

func TestRunNamesTheStepThatFailed(t *testing.T) {
	machine := signedIn()
	machine.On("git", commandtest.Fail(128))

	out, err := call(machine, held(t), "shop", "001")

	if command.Code(err) != 128 || !strings.HasPrefix(err.Error(), "Clone the repo: ") || strings.Contains(out, "✓") {
		t.Errorf("mosaic run = %q, %v, want the clone named with the exit code 128 and no success said", out, err)
	}
}

func TestRunRefusesAProjectOrAnIssueMosaicDoesNotHold(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want error
	}{
		{"a project Mosaic does not hold", []string{"blog", "001"}, project.ErrNoProject},
		{"an issue the project does not hold", []string{"shop", "007"}, issue.ErrNoIssue},
	}
	for _, c := range cases {
		machine := &commandtest.Fake{}

		out, err := call(machine, held(t), c.args...)

		if !errors.Is(err, c.want) || out != "" || len(machine.Calls) != 0 {
			t.Errorf("%s: mosaic run = %q, %v after the commands %q, want %v and nothing done", c.name, out, err, machine.Calls, c.want)
		}
	}
}

func TestRunNeedsAProjectAndAnIssue(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"nothing", nil, "wrong use of the command: it takes 2 values and got 0 (usage: run <project> <issue>)"},
		{"no issue", []string{"shop"}, "wrong use of the command: it takes 2 values and got 1 (usage: run <project> <issue>)"},
		{"two issues", []string{"shop", "001", "002"}, "wrong use of the command: it takes 2 values and got 3 (usage: run <project> <issue>)"},
	}
	for _, c := range cases {
		machine := &commandtest.Fake{}

		_, err := call(machine, held(t), c.args...)

		if err == nil || err.Error() != c.want || len(machine.Calls) != 0 {
			t.Errorf("%s: mosaic run = %v after the commands %q, want %q and nothing done", c.name, err, machine.Calls, c.want)
		}
	}
}
