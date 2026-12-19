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
	return &cobra.Command{
		Use:     "run <project> <issue>",
		Short:   "Let the coding agent work on an issue of a project, in a container of its own",
		Example: "  mosaic run shop 001",
		Args:    cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			running := flow.Flow{Store: app.Store, Runner: app.Runner, Out: app.Out, Now: time.Now, Getenv: app.Getenv}
			return running.Run(cmd.Context(), args[0], args[1])
		},
	}
}
