// Package projectcmd holds the commands of mosaic project.
package projectcmd

import (
	"github.com/spf13/cobra"

	"github.com/agentic-software-engineers/mosaic/internal/cli"
)

// New is the command group mosaic project.
func New(app *cli.App) *cobra.Command {
	group := cli.Group("project", "Manage the projects Mosaic builds")
	group.AddCommand(newAdd(app), newList(app))
	return group
}
