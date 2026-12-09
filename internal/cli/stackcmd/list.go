package stackcmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/agentic-software-engineers/mosaic/internal/cli"
	"github.com/agentic-software-engineers/mosaic/internal/stack"
)

// newList is the command mosaic stack list.
func newList(app *cli.App) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List the stacks a project can be made of",
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			for _, name := range stack.Names() {
				if _, err := fmt.Fprintln(app.Out, name); err != nil {
					return err
				}
			}
			return nil
		},
	}
}
