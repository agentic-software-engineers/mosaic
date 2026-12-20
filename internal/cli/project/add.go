package project

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/agentic-software-engineers/mosaic/internal/agent"
	"github.com/agentic-software-engineers/mosaic/internal/cli"
	"github.com/agentic-software-engineers/mosaic/internal/host"
	"github.com/agentic-software-engineers/mosaic/internal/project"
	"github.com/agentic-software-engineers/mosaic/internal/stack"
)

// newAdd is the command mosaic project add.
func newAdd(app *cli.App) *cobra.Command {
	var repo, hostName, stackName, agentName string
	cmd := &cobra.Command{
		Use:     "add <name>",
		Short:   "Take a project into Mosaic",
		Example: "  mosaic project add shop --repo https://github.com/team/shop.git --host github --stack plain --agent claude",
		Args:    cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			return add(app, project.Project{Name: args[0], Repo: repo, Host: hostName, Stack: stackName, Agent: agentName})
		},
	}
	cmd.Flags().StringVar(&repo, "repo", "", "the https address Git clones the project from")
	cmd.Flags().StringVar(&hostName, "host", "", "the kind of Git host the repo lies at, one of: "+strings.Join(host.Names(), ", "))
	cmd.Flags().StringVar(&stackName, "stack", "", "what the project is made of, one of mosaic stack list")
	cmd.Flags().StringVar(&agentName, "agent", "", "the coding agent that builds the issues, one of: "+strings.Join(agent.Names(), ", "))
	for _, required := range []string{"repo", "host", "stack", "agent"} {
		// The flag was added a few lines above: marking it cannot fail.
		_ = cmd.MarkFlagRequired(required)
	}
	return cmd
}

// add takes a project into Mosaic. The repo is not asked for: whether it can be reached shows in the first run of
// the project.
func add(app *cli.App, p project.Project) error {
	if err := stack.Check(p.Stack); err != nil {
		return err
	}
	if err := project.Add(app.Store, p); err != nil {
		return err
	}
	_, err := fmt.Fprintf(app.Out, "✓ %s is added\n", p.Name)
	return err
}
