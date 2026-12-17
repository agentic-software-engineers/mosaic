// Package agent is the coding agent that builds the issues of a project. Mosaic does everything around the coding
// itself: the agent only changes the code.
package agent

import (
	"fmt"
	"strings"

	"github.com/agentic-software-engineers/mosaic/internal/fault"
)

// ErrNoAgent is the error for an agent Mosaic has no way to.
var ErrNoAgent = fault.Invalid("no such agent")

// Agent is one coding agent. Of finds it by its name.
type Agent struct {
	// Name is the agent as a project names it.
	Name string
}

// agents are the agents Mosaic has a way to, in the order of their names.
var agents = []Agent{
	{Name: "claude"},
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
