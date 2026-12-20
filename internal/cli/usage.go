package cli

import (
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/agentic-software-engineers/mosaic/internal/fault"
)

// ErrUsage is the error for a command that is called another way than it is used.
var ErrUsage = fault.Invalid("wrong use of the command")

// usage is the error for a wrong use of a command: what is wrong, and how the command is called with its values.
func usage(cmd *cobra.Command, problem string) error {
	called := cmd.CommandPath() + strings.TrimPrefix(cmd.Use, cmd.Name())
	return fmt.Errorf("%w: %s (usage: %s)", ErrUsage, problem, called)
}

// Values is the rule of a command that takes exactly the given count of values behind its name.
func Values(count int) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		if len(args) != count {
			return usage(cmd, fmt.Sprintf("it takes %s and got %d", values(count), len(args)))
		}
		return nil
	}
}

// values says a count of values in words.
func values(count int) string {
	switch count {
	case 0:
		return "no value"
	case 1:
		return "1 value"
	default:
		return fmt.Sprintf("%d values", count)
	}
}

// Needs checks that the named switches of a command are given.
func Needs(cmd *cobra.Command, names ...string) error {
	var missing []string
	for _, name := range names {
		if !cmd.Flags().Changed(name) {
			missing = append(missing, "--"+name)
		}
	}
	if len(missing) > 0 {
		return usage(cmd, "it needs "+strings.Join(missing, ", "))
	}
	return nil
}

// FlagError is the error for a switch a command does not have or cannot read. It is given to a command as its
// way to report such a switch, so that every wrong use has the same form.
func FlagError(cmd *cobra.Command, err error) error {
	return usage(cmd, err.Error())
}

// The exit codes of the program: one for every kind of error, and 1 for every other failure, such as a program
// that ended with an error.
var exitCodes = []struct {
	kind error
	code int
}{
	{fault.ErrInvalid, 2},
	{fault.ErrNotExist, 3},
	{fault.ErrExists, 4},
	{fault.ErrTooLarge, 5},
	{fault.ErrBusy, 6},
	{fault.ErrUnavailable, 7},
}

// ExitCodes says in words what every exit code of the program stands for. The help of the program shows it.
const ExitCodes = `Exit codes:
  0  the command did its work
  1  a step failed, such as a program that ended with an error
  2  the command was called another way than it is used, or a value breaks a rule
  3  what was named does not exist
  4  what was to be made exists already
  5  something is above its size limit
  6  the project is being worked on
  7  something Mosaic needs on this machine is not ready`

// ExitCode is the exit code of the program for an error: 0 for none, the code of its kind, and 1 for an error
// that has no kind.
func ExitCode(err error) int {
	if err == nil {
		return 0
	}
	for _, exit := range exitCodes {
		if errors.Is(err, exit.kind) {
			return exit.code
		}
	}
	return 1
}
