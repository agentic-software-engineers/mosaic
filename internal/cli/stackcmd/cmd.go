// Package stackcmd holds the commands of mosaic stack.
package stackcmd

import (
	"github.com/spf13/cobra"

	"github.com/agentic-software-engineers/mosaic/internal/cli"
)

// New is the command group mosaic stack.
func New(app *cli.App) *cobra.Command {
	group := cli.Group("stack", "Show what a project can be made of")
	group.AddCommand(newList(app))
	return group
}
