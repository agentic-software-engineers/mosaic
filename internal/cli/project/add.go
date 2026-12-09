package project

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/agentic-software-engineers/mosaic/internal/cli"
	"github.com/agentic-software-engineers/mosaic/internal/fault"
	"github.com/agentic-software-engineers/mosaic/internal/project"
	"github.com/agentic-software-engineers/mosaic/internal/stack"
)

// ErrOption is the error for an option that is not given as name=value, or that is given twice.
var ErrOption = fault.Invalid("an option is given once, as name=value")

// newAdd is the command mosaic project add.
func newAdd(app *cli.App) *cobra.Command {
	var repo, stackName string
	var given []string
	cmd := &cobra.Command{
		Use:     "add <name>",
		Short:   "Take a project into Mosaic",
		Example: "  mosaic project add shop --repo https://github.com/team/shop.git --stack laravel-php --option kit=blank",
		Args:    cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			return add(app, args[0], repo, stackName, given)
		},
	}
	cmd.Flags().StringVar(&repo, "repo", "", "the https address Git clones the project from")
	cmd.Flags().StringVar(&stackName, "stack", "", "what the project is made of, one of mosaic stack list")
	cmd.Flags().StringArrayVar(&given, "option", nil, "an option of the stack as name=value, once per option")
	for _, required := range []string{"repo", "stack"} {
		// The flag was added three lines above: marking it cannot fail.
		_ = cmd.MarkFlagRequired(required)
	}
	return cmd
}

// add takes a project into the store, with the given options of its stack and the defaults for the others.
func add(app *cli.App, name, repo, stackName string, given []string) error {
	named, err := options(given)
	if err != nil {
		return err
	}
	read, err := stack.Read(stackName)
	if err != nil {
		return err
	}
	filled, err := read.Fill(named)
	if err != nil {
		return err
	}
	p := project.Project{Name: name, Repo: repo, Stack: stackName, Options: filled}
	if err := project.Add(app.Store, p); err != nil {
		return err
	}
	parts := []string{p.Stack}
	for _, option := range slices.Sorted(maps.Keys(filled)) {
		parts = append(parts, option+" "+filled[option])
	}
	_, err = fmt.Fprintf(app.Out, "✓ %s is added (%s)\n", name, strings.Join(parts, ", "))
	return err
}

// options makes the list of options out of what --option was given.
func options(given []string) (map[string]string, error) {
	named := make(map[string]string, len(given))
	for _, entry := range given {
		name, value, found := strings.Cut(entry, "=")
		if _, twice := named[name]; !found || twice {
			return nil, fmt.Errorf("%w: %q", ErrOption, entry)
		}
		named[name] = value
	}
	return named, nil
}
