package issue

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/agentic-software-engineers/mosaic/internal/cli"
	"github.com/agentic-software-engineers/mosaic/internal/issue"
)

// newAdd is the command mosaic issue add.
func newAdd(app *cli.App) *cobra.Command {
	var title, description, branch string
	var inputs []string
	cmd := &cobra.Command{
		Use:     "add <project>",
		Short:   "Enter an issue of a project",
		Example: `  mosaic issue add shop --title "Notes" --description "A page for notes." --branch feat/notes --input sketch.png`,
		Args:    cli.Values(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := cli.Needs(cmd, "title", "description", "branch"); err != nil {
				return err
			}
			return add(app, args[0], title, description, branch, inputs)
		},
	}
	cmd.Flags().StringVar(&title, "title", "", "what the issue is about, in one line")
	cmd.Flags().StringVar(&description, "description", "", "what is to be built")
	cmd.Flags().StringVar(&branch, "branch", "", "the branch the issue is built on, as <type>/<name>, such as feat/notes")
	cmd.Flags().StringArrayVar(&inputs, "input", nil, "a document for the issue, kept as it is, once per document")
	return cmd
}

// add enters a new issue of a project, with its branch and its documents. A document that cannot be copied takes
// the issue away again.
func add(app *cli.App, projectName, title, description, branch string, inputs []string) error {
	if err := issue.CheckInputs(inputs); err != nil {
		return err
	}
	added, err := issue.Add(app.Store, projectName, title, description, branch)
	if err != nil {
		return err
	}
	for _, input := range inputs {
		if err := issue.AddInput(app.Store, projectName, added.Number, input); err != nil {
			// An issue is entered whole or not at all.
			return errors.Join(err, issue.Remove(app.Store, projectName, added.Number))
		}
	}
	_, err = fmt.Fprintf(app.Out, "✓ Issue %s of %s is entered\n", added.Number, projectName)
	return err
}
