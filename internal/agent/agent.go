// Package agent is the coding agent that builds the issues of a project. Mosaic does everything around the coding
// itself: the agent only changes the code and commits it.
package agent

import (
	"fmt"
	"slices"
	"strings"

	"github.com/agentic-software-engineers/mosaic/internal/fault"
)

// ErrNoAgent is the error for an agent Mosaic has no way to.
var ErrNoAgent = fault.Invalid("no such agent")

// ErrSignIn is the error for a machine that holds no sign-in of the agent.
var ErrSignIn = fault.Unavailable("the coding agent has no sign-in on this machine")

// Agent is one coding agent. Of finds it by its name: an Agent made any other way has no command.
type Agent struct {
	// Name is the agent as a project names it.
	Name string
	// signIn names the variables of which one holds the sign-in of the agent. Mosaic knows the names only: the
	// stack hands the variables on to the container, and no value is ever read.
	signIn []string
	// trust names the variable from which the program of the agent reads a file of certificates it is to trust
	// on top of its own.
	trust string
	// command starts the agent in a container, in the folder of the code. The agent reads its task as its input
	// and may do everything there: the container is what keeps it in.
	command []string
}

// agents are the agents Mosaic has a way to, in the order of their names.
var agents = []Agent{
	{
		Name:   "claude",
		signIn: []string{"CLAUDE_CODE_OAUTH_TOKEN", "ANTHROPIC_API_KEY"},
		// Claude Code runs on Node.
		trust: "NODE_EXTRA_CA_CERTS",
		// The settings lie in the image of the stack. stream-json prints every step of the agent as a line of its
		// own, which the log of the run keeps.
		command: []string{
			"claude", "--print", "--dangerously-skip-permissions", "--settings", "/etc/mosaic/claude/settings.json",
			"--output-format", "stream-json", "--verbose",
		},
	},
}

// Names lists the agents a project can name.
func Names() []string {
	names := make([]string, len(agents))
	for i, a := range agents {
		names[i] = a.Name
	}
	return names
}

// Of finds the agent of the given name.
func Of(name string) (Agent, error) {
	for _, a := range agents {
		if a.Name == name {
			return a, nil
		}
	}
	return Agent{}, fmt.Errorf("%w (the agents are %s)", ErrNoAgent, strings.Join(Names(), ", "))
}

// Command is the command that starts the agent in a container.
func (a Agent) Command() []string {
	return slices.Clone(a.command)
}

// Trust names the variable from which the program of the agent reads a file of further certificates.
func (a Agent) Trust() string {
	return a.trust
}

// CheckSignIn checks that the machine holds a sign-in of the agent: one of its variables is set. It asks for the
// variables by their names and looks only at whether they hold something.
func (a Agent) CheckSignIn(getenv func(string) string) error {
	for _, name := range a.signIn {
		if getenv(name) != "" {
			return nil
		}
	}
	return fmt.Errorf("%w: set %s", ErrSignIn, strings.Join(a.signIn, " or "))
}

// Task is what the agent is told to do for one issue: the title and the description of the issue, the documents
// that were handed in with it, and the rules of a run.
func Task(title, description, documentsDir string, documents []string) string {
	var task strings.Builder
	task.WriteString("You build one issue of a software project. The code of the project lies in the current folder, ")
	task.WriteString("on the branch of the issue.\n\n")
	fmt.Fprintf(&task, "# %s\n\n%s\n\n", title, strings.TrimSpace(description))
	if len(documents) > 0 {
		fmt.Fprintf(&task, "Documents of this issue lie in %s:\n\n", documentsDir)
		for _, document := range documents {
			fmt.Fprintf(&task, "- %s\n", document)
		}
		task.WriteString("\n")
	}
	task.WriteString("The rules of this run:\n\n")
	task.WriteString("- Commit all your work on the current branch. What is not committed when you end is lost.\n")
	task.WriteString("- Stay on the current branch and do not push: the program that started you hands your commits in.\n")
	task.WriteString("- Only a few addresses of the network are open to you. Work with the code and the documents.\n")
	return task.String()
}
