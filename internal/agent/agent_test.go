package agent_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/agentic-software-engineers/mosaic/internal/agent"
	"github.com/agentic-software-engineers/mosaic/internal/fault"
)

func TestNamesListsTheAgentsMosaicHasAWayTo(t *testing.T) {
	names := agent.Names()

	if want := []string{"claude"}; !reflect.DeepEqual(names, want) {
		t.Errorf("Names = %v, want %v", names, want)
	}
	// The list handed out is a copy: changing it adds no agent.
	names[0] = "codex"
	if _, err := agent.Of("codex"); !errors.Is(err, agent.ErrNoAgent) {
		t.Errorf("Of = %v after the handed-out list was changed, want %v", err, agent.ErrNoAgent)
	}
}

func TestOfFindsAnAgentByItsName(t *testing.T) {
	a, err := agent.Of("claude")

	if err != nil || a.Name != "claude" {
		t.Errorf("Of = the agent %q, %v, want claude", a.Name, err)
	}
}

func TestOfRefusesWhatIsNoAgentAndNamesTheAgents(t *testing.T) {
	for _, name := range []string{"", "codex", "Claude", "claude code", "claude-fable-5-2", "--print"} {
		_, err := agent.Of(name)

		if want := "no such agent (the agents are claude)"; !errors.Is(err, agent.ErrNoAgent) || err.Error() != want {
			t.Errorf("name %q: Of = %v, want %q", name, err, want)
		}
	}
}

func TestCommandStartsClaudeCodeWithoutQuestionsWithItsSettingsAndWithEveryStepPrinted(t *testing.T) {
	a, _ := agent.Of("claude")

	command := a.Command()

	want := []string{
		"claude", "--print", "--dangerously-skip-permissions", "--settings", "/etc/mosaic/claude/settings.json",
		"--output-format", "stream-json", "--verbose",
	}
	if !reflect.DeepEqual(command, want) {
		t.Errorf("Command = %q, want %q", command, want)
	}
	// The command handed out is a copy: changing it changes no agent.
	command[0] = "sh"
	if again := a.Command(); again[0] != "claude" {
		t.Errorf("Command = %q after the handed-out command was changed, want claude first", again)
	}
}

func TestTrustNamesTheVariableClaudeCodeReadsCertificatesFrom(t *testing.T) {
	a, _ := agent.Of("claude")

	if got := a.Trust(); got != "NODE_EXTRA_CA_CERTS" {
		t.Errorf("Trust = %q, want the variable of a program on Node", got)
	}
}

func TestCheckSignInTakesEitherVariableThatHoldsSomething(t *testing.T) {
	a, _ := agent.Of("claude")
	cases := map[string]map[string]string{
		"the token of a subscription": {"CLAUDE_CODE_OAUTH_TOKEN": "x"},
		"a key of the API":            {"ANTHROPIC_API_KEY": "x"},
		"both":                        {"CLAUDE_CODE_OAUTH_TOKEN": "x", "ANTHROPIC_API_KEY": "x"},
	}
	for name, environment := range cases {
		if err := a.CheckSignIn(func(variable string) string { return environment[variable] }); err != nil {
			t.Errorf("%s: CheckSignIn = %v, want the sign-in found", name, err)
		}
	}
}

func TestCheckSignInNamesTheVariablesWhenNoneHoldsSomething(t *testing.T) {
	a, _ := agent.Of("claude")
	asked := []string{}

	err := a.CheckSignIn(func(variable string) string {
		asked = append(asked, variable)
		return ""
	})

	want := "the coding agent has no sign-in on this machine: neither CLAUDE_CODE_OAUTH_TOKEN nor ANTHROPIC_API_KEY is set"
	if !errors.Is(err, agent.ErrSignIn) || err.Error() != want {
		t.Errorf("CheckSignIn = %v, want %q", err, want)
	}
	if !reflect.DeepEqual(asked, []string{"CLAUDE_CODE_OAUTH_TOKEN", "ANTHROPIC_API_KEY"}) {
		t.Errorf("the variables asked for were %q, want the two of the sign-in and no other", asked)
	}
}

func TestTaskHoldsTheIssueItsDocumentsAndTheRulesOfARun(t *testing.T) {
	task := agent.Task("# Notes\n\nA page for notes.\n\n- with a title\n", "/workspace/issue/issue.md", "/workspace/issue/input", []string{"concept.md", "sketch.png"})

	want := "You build one issue of a software project. The code of the project lies in the current folder, on the branch of the issue.\n" +
		"\n" +
		"# Notes\n" +
		"\n" +
		"A page for notes.\n\n- with a title\n" +
		"\n" +
		"The issue lies in /workspace/issue/issue.md as well.\n" +
		"\n" +
		"Documents of this issue lie in /workspace/issue/input:\n" +
		"\n" +
		"- concept.md\n" +
		"- sketch.png\n" +
		"\n" +
		"The rules of this run:\n" +
		"\n" +
		"- Commit all your work on the current branch.\n" +
		"- Stay on the current branch and do not push.\n"
	if task != want {
		t.Errorf("Task = %q, want %q", task, want)
	}
}

func TestTaskOfAnIssueWithoutDocumentsNamesNone(t *testing.T) {
	task := agent.Task("# Notes\n\nA page for notes.\n", "/workspace/issue/issue.md", "/workspace/issue/input", nil)

	want := "# Notes\n\nA page for notes.\n\nThe issue lies in /workspace/issue/issue.md as well.\n\nThe rules of this run:\n"
	if strings.Contains(task, "Documents") || !strings.Contains(task, want) {
		t.Errorf("Task = %q, want the issue and its file followed by the rules, with no word about documents", task)
	}
}

func TestEveryErrorOfAnAgentHasItsKind(t *testing.T) {
	kinds := map[error]error{
		agent.ErrNoAgent: fault.ErrInvalid,
		agent.ErrSignIn:  fault.ErrUnavailable,
	}
	for err, kind := range kinds {
		if !errors.Is(err, kind) {
			t.Errorf("%q is not of the kind %q", err, kind)
		}
	}
}
