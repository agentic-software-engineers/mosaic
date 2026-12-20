// Package cli holds what every command of the command line works with.
package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/agentic-software-engineers/mosaic/internal/command"
	"github.com/agentic-software-engineers/mosaic/internal/fault"
	"github.com/agentic-software-engineers/mosaic/internal/store"
)

// homeVariable names the environment variable that says where Mosaic keeps its files.
const homeVariable = "MOSAIC_HOME"

// cageVariable names the variable every cage of o3s sets: the placeholder its programs send in place of a secret.
const cageVariable = "O3S_MARKER"

// ErrNoCage is the error for a machine that is no cage of o3s.
var ErrNoCage = fault.Unavailable("Mosaic is an extension of o3s and runs only in one of its cages")

// ErrHome is the error for a data folder that is not given as a full path.
var ErrHome = fault.Invalid("MOSAIC_HOME is a full path, from the root folder on")

// App is what every command works with.
type App struct {
	// Out takes what a command has to say.
	Out io.Writer
	// Store is the folder Mosaic keeps its files in.
	Store *store.Store
	// Runner runs the programs of the machine: git, docker and the program of the Git host.
	Runner command.Runner
	// Getenv reads a variable of the environment Mosaic runs in.
	Getenv func(string) string
}

// CheckCage checks that Mosaic runs in a cage of o3s. o3s keeps the secrets out of the cage and decides what the
// cage reaches in the network. Mosaic builds on both and brings no guard of its own for them.
func (a *App) CheckCage() error {
	if a.Getenv(cageVariable) == "" {
		return fmt.Errorf("%w: %s is not set", ErrNoCage, cageVariable)
	}
	return nil
}

// Home is the folder Mosaic keeps its files in: the one MOSAIC_HOME names, else .local/share/mosaic in the home
// folder of the user.
func Home() (string, error) {
	if home := os.Getenv(homeVariable); home != "" {
		if !filepath.IsAbs(home) {
			return "", fmt.Errorf("%w: %q", ErrHome, home)
		}
		return filepath.Clean(home), nil
	}
	user, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(user, ".local", "share", "mosaic"), nil
}

// Group is a command that only holds other commands, such as mosaic project. Called alone it shows them, and a
// command it does not hold is a wrong use.
func Group(use, short string) *cobra.Command {
	group := &cobra.Command{
		Use:   use,
		Short: short,
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return nil
			}
			var held []string
			for _, sub := range cmd.Commands() {
				if sub.IsAvailableCommand() {
					held = append(held, sub.Name())
				}
			}
			return fmt.Errorf("%w: %s has no command %q (its commands: %s)", ErrUsage, cmd.CommandPath(), args[0], strings.Join(held, ", "))
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}
	group.SetFlagErrorFunc(FlagError)
	return group
}
