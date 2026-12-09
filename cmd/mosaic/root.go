package main

import (
	"github.com/spf13/cobra"

	"github.com/agentic-software-engineers/mosaic/internal/cli"
	"github.com/agentic-software-engineers/mosaic/internal/cli/projectcmd"
	"github.com/agentic-software-engineers/mosaic/internal/cli/stackcmd"
)

// version is the version of this build. A release sets it, a build from the source has none.
var version = "dev"

// newRoot is the command mosaic with all its groups.
func newRoot(app *cli.App) *cobra.Command {
	root := cli.Group("mosaic", "Build the issues of your projects, from the issue to the pull request")
	root.Version = version
	// An error is printed once, where the program ends, and without the help text behind it.
	root.SilenceErrors = true
	root.SilenceUsage = true
	root.SetOut(app.Out)
	root.AddCommand(projectcmd.New(app), stackcmd.New(app))
	return root
}
