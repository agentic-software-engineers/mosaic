package issue

import (
	"github.com/spf13/cobra"

	"github.com/agentic-software-engineers/mosaic/internal/cli"
	"github.com/agentic-software-engineers/mosaic/internal/flow"
)

// newRemove is the command mosaic issue remove.
func newRemove(app *cli.App) *cobra.Command {
	return &cobra.Command{
		Use:     "remove <project> <number>",
		Short:   "Give an issue up: take away what its run left and delete it",
		Example: "  mosaic issue remove shop 001",
		Args:    cli.Values(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			removing := flow.Flow{Store: app.Store, Runner: app.Runner, Out: app.Out}
			return removing.Remove(cmd.Context(), args[0], args[1])
		},
	}
}
