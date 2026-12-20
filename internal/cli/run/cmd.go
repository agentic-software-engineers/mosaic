// Package run holds the command mosaic run.
package run

import (
	"time"

	"github.com/spf13/cobra"

	"github.com/agentic-software-engineers/mosaic/internal/cli"
	"github.com/agentic-software-engineers/mosaic/internal/flow"
)

// New is the command mosaic run.
func New(app *cli.App) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "run <project> <issue>",
		Short:   "Build an issue of a project, from the clone of its repo to the pull request",
		Example: "  mosaic run shop 001",
		Args:    cli.Values(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			running := flow.Flow{Store: app.Store, Runner: app.Runner, Out: app.Out, Now: time.Now, Getenv: app.Getenv, AgentTime: flow.AgentTime}
			return running.Run(cmd.Context(), args[0], args[1])
		},
	}
	cmd.SetFlagErrorFunc(cli.FlagError)
	return cmd
}
