// Package issue holds the commands of mosaic issue.
package issue

import (
	"github.com/spf13/cobra"

	"github.com/agentic-software-engineers/mosaic/internal/cli"
)

// New is the command group mosaic issue.
func New(app *cli.App) *cobra.Command {
	group := cli.Group("issue", "Manage the issues of a project")
	group.AddCommand(newAdd(app), newList(app), newRemove(app), newShow(app))
	return group
}
