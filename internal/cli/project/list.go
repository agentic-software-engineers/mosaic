package project

import (
	"fmt"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/agentic-software-engineers/mosaic/internal/cli"
	"github.com/agentic-software-engineers/mosaic/internal/project"
)

// newList is the command mosaic project list.
func newList(app *cli.App) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List the projects with their stack and their repo",
		Args:  cli.Values(0),
		RunE: func(*cobra.Command, []string) error {
			projects, err := project.List(app.Store)
			if err != nil {
				return err
			}
			if len(projects) == 0 {
				_, err := fmt.Fprintln(app.Out, "No projects.")
				return err
			}
			// The columns are as wide as their longest entry, with two spaces between them.
			table := tabwriter.NewWriter(app.Out, 0, 0, 2, ' ', 0)
			for _, p := range projects {
				if _, err := fmt.Fprintf(table, "%s\t%s\t%s\n", p.Name, p.Stack, p.Repo); err != nil {
					return err
				}
			}
			return table.Flush()
		},
	}
}
