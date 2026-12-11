package issue

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/agentic-software-engineers/mosaic/internal/cli"
	"github.com/agentic-software-engineers/mosaic/internal/issue"
)

// newShow is the command mosaic issue show.
func newShow(app *cli.App) *cobra.Command {
	return &cobra.Command{
		Use:     "show <project> <number>",
		Short:   "Show an issue with its state, its documents and its description",
		Example: "  mosaic issue show shop 001",
		Args:    cobra.ExactArgs(2),
		RunE: func(_ *cobra.Command, args []string) error {
			return show(app, args[0], args[1])
		},
	}
}

// show writes an issue: its head, a line for each thing it has, and its description.
func show(app *cli.App, projectName, number string) error {
	shown, err := issue.Read(app.Store, projectName, number)
	if err != nil {
		return err
	}
	description, err := issue.Description(app.Store, projectName, number)
	if err != nil {
		return err
	}
	documents, err := issue.Inputs(app.Store, projectName, number)
	if err != nil {
		return err
	}
	lines := []string{
		shown.Number + " " + shown.Title,
		fmt.Sprintf("%s, %s", shown.State, shown.Entered.Format("2006-01-02 15:04 MST")),
	}
	if shown.Branch != "" {
		lines = append(lines, "branch: "+shown.Branch)
	}
	if shown.PullRequest != "" {
		lines = append(lines, "pull request: "+shown.PullRequest)
	}
	if len(documents) > 0 {
		lines = append(lines, "documents: "+strings.Join(documents, ", "))
	}
	lines = append(lines, "", strings.TrimRight(description, "\n"))
	_, err = fmt.Fprintln(app.Out, strings.Join(lines, "\n"))
	return err
}
