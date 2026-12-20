package run

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/agentic-software-engineers/mosaic/internal/cli"
	"github.com/agentic-software-engineers/mosaic/internal/command"
	"github.com/agentic-software-engineers/mosaic/internal/commandtest"
	"github.com/agentic-software-engineers/mosaic/internal/issue"
	"github.com/agentic-software-engineers/mosaic/internal/project"
	"github.com/agentic-software-engineers/mosaic/internal/store"
	"github.com/agentic-software-engineers/mosaic/internal/storetest"
)

// call runs mosaic run with the given words over the given store, on the given stand-in for the programs of the
// machine, and hands back what it wrote.
func call(machine *commandtest.Fake, s *store.Store, args ...string) (string, error) {
	var out bytes.Buffer
	cmd := New(&cli.App{Out: &out, Store: s, Runner: machine, Getenv: commandtest.SignedIn})
	cmd.SilenceErrors = true
	cmd.SilenceUsage = true
	cmd.SetArgs(args)
	err := cmd.Execute()
	return out.String(), err
}

func TestRunOpensTheProjectOnTheMachineAndTakesItAway(t *testing.T) {
	machine := commandtest.Machine()

	out, err := call(machine, storetest.WithIssue(t), "shop", "001")

	if err != nil || !strings.HasPrefix(out, "Running issue 001 of shop (plain)\n") || !strings.HasSuffix(out, "\n✓ Issue 001 of shop is built: https://example.com/team/shop/pull/7\n") {
		t.Fatalf("mosaic run = %q, %v, want the run said from its start to its end", out, err)
	}
	first, last := machine.Calls[0], machine.Calls[len(machine.Calls)-1]
	if !strings.HasPrefix(first, "gh api ") || !strings.HasSuffix(last, "down --volumes --remove-orphans") {
		t.Errorf("the commands went from %q to %q, want them from the question for the account to the removal of the folder", first, last)
	}
}

func TestRunNamesTheStepThatFailed(t *testing.T) {
	machine := commandtest.Machine()
	machine.On("git", commandtest.Fail(128))

	out, err := call(machine, storetest.WithIssue(t), "shop", "001")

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

		out, err := call(machine, storetest.WithIssue(t), c.args...)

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

		_, err := call(machine, storetest.WithIssue(t), c.args...)

		if err == nil || err.Error() != c.want || len(machine.Calls) != 0 {
			t.Errorf("%s: mosaic run = %v after the commands %q, want %q and nothing done", c.name, err, machine.Calls, c.want)
		}
	}
}
