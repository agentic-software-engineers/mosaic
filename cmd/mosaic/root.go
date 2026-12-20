package main

import (
	"github.com/spf13/cobra"

	"github.com/agentic-software-engineers/mosaic/internal/cli"
	"github.com/agentic-software-engineers/mosaic/internal/cli/issue"
	"github.com/agentic-software-engineers/mosaic/internal/cli/project"
	runcmd "github.com/agentic-software-engineers/mosaic/internal/cli/run"
	"github.com/agentic-software-engineers/mosaic/internal/cli/stack"
)

// version is the version of this build. A release sets it, a build from the source has none.
var version = "dev"

// newRoot is the command mosaic with all its groups and commands.
func newRoot(app *cli.App) *cobra.Command {
	root := cli.Group("mosaic", "Build the issues of your projects, from the issue to the pull request")
	root.Long = root.Short + "\n\n" + cli.ExitCodes
	root.Version = version
	// An error is printed once, where the program ends, and without the help text behind it.
	root.SilenceErrors = true
	root.SilenceUsage = true
	root.SetOut(app.Out)
	// Before every command: Mosaic works in a cage of o3s and nowhere else. The help and the version are shown
	// everywhere.
	root.PersistentPreRunE = func(cmd *cobra.Command, _ []string) error {
		if cmd.Name() == "help" {
			return nil
		}
		return app.CheckCage()
	}
	root.AddCommand(issue.New(app), project.New(app), runcmd.New(app), stack.New(app))
	return root
}
