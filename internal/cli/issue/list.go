package issue

import (
	"fmt"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/agentic-software-engineers/mosaic/internal/cli"
	"github.com/agentic-software-engineers/mosaic/internal/issue"
)

// newList is the command mosaic issue list.
func newList(app *cli.App) *cobra.Command {
	return &cobra.Command{
		Use:   "list <project>",
		Short: "List the issues of a project with their number, their state and their title",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			issues, err := issue.List(app.Store, args[0])
			if err != nil {
				return err
			}
			if len(issues) == 0 {
				_, err := fmt.Fprintln(app.Out, "No issues.")
				return err
			}
			// The columns are as wide as their longest entry, with two spaces between them.
			table := tabwriter.NewWriter(app.Out, 0, 0, 2, ' ', 0)
			for _, i := range issues {
				if _, err := fmt.Fprintf(table, "%s\t%s\t%s\n", i.Number, i.State, i.Title); err != nil {
					return err
				}
			}
			return table.Flush()
		},
	}
}
