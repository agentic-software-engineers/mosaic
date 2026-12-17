package project

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/agentic-software-engineers/mosaic/internal/agent"
	"github.com/agentic-software-engineers/mosaic/internal/cli"
	"github.com/agentic-software-engineers/mosaic/internal/fault"
	"github.com/agentic-software-engineers/mosaic/internal/flow"
	"github.com/agentic-software-engineers/mosaic/internal/host"
	"github.com/agentic-software-engineers/mosaic/internal/project"
	"github.com/agentic-software-engineers/mosaic/internal/stack"
)

// ErrOption is the error for an option that is not given as name=value, or that is given twice.
var ErrOption = fault.Invalid("an option is given once, as name=value")

// newAdd is the command mosaic project add.
func newAdd(app *cli.App) *cobra.Command {
	var repo, hostName, stackName, agentName string
	var given []string
	cmd := &cobra.Command{
		Use:     "add <name>",
		Short:   "Take a project into Mosaic: open it once on this machine and save it",
		Example: "  mosaic project add shop --repo https://github.com/team/shop.git --host github --stack laravel-php --agent claude --option kit=blank",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return add(cmd.Context(), app, project.Project{Name: args[0], Repo: repo, Host: hostName, Stack: stackName, Agent: agentName}, given)
		},
	}
	cmd.Flags().StringVar(&repo, "repo", "", "the https address Git clones the project from")
	cmd.Flags().StringVar(&hostName, "host", "", "the kind of Git host the repo lies at, one of: "+strings.Join(host.Names(), ", "))
	cmd.Flags().StringVar(&stackName, "stack", "", "what the project is made of, one of mosaic stack list")
	cmd.Flags().StringVar(&agentName, "agent", "", "the coding agent that builds the issues, one of: "+strings.Join(agent.Names(), ", "))
	cmd.Flags().StringArrayVar(&given, "option", nil, "an option of the stack as name=value, once per option")
	for _, required := range []string{"repo", "host", "stack", "agent"} {
		// The flag was added a few lines above: marking it cannot fail.
		_ = cmd.MarkFlagRequired(required)
	}
	return cmd
}

// add takes a project into Mosaic, with the given options of its stack and the defaults for the others.
func add(ctx context.Context, app *cli.App, p project.Project, given []string) error {
	named, err := options(given)
	if err != nil {
		return err
	}
	read, err := stack.Read(p.Stack)
	if err != nil {
		return err
	}
	p.Options, err = read.Fill(named)
	if err != nil {
		return err
	}
	adding := flow.Flow{Store: app.Store, Runner: app.Runner, Out: app.Out, Now: time.Now}
	return adding.Add(ctx, p)
}

// options makes the list of options out of what --option was given.
func options(given []string) (map[string]string, error) {
	named := make(map[string]string, len(given))
	for _, entry := range given {
		name, value, found := strings.Cut(entry, "=")
		if _, twice := named[name]; !found || twice {
			return nil, fmt.Errorf("%w: %q", ErrOption, entry)
		}
		named[name] = value
	}
	return named, nil
}
