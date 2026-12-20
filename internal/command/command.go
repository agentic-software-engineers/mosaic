// Package command runs the programs Mosaic drives: git, docker and the program of the Git host.
package command

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/agentic-software-engineers/mosaic/internal/fault"
)

// ErrUnsafeValue is the error for a value from outside that a program would read as a switch.
var ErrUnsafeValue = fault.Invalid("a value given to a program is not empty and does not start with a hyphen")

// Command is one program to run.
type Command struct {
	// Empty means the folder Mosaic itself runs in.
	Dir  string
	Name string
	Args []string
	// Set holds variables the program gets on top of the environment, each as NAME=value.
	Set []string
	// In holds what the program reads as its input. Without it the program reads nothing.
	In  io.Reader
	Out io.Writer
	Err io.Writer
}

func (c Command) String() string {
	return strings.Join(append([]string{c.Name}, c.Args...), " ")
}

// WithValues is the command with values from outside added behind its arguments. It is the way for a value that
// has no check of its own, such as the address of a repo: a value that is empty or starts with a hyphen is
// refused. A value its own block has checked, such as a branch, stands in Args.
func (c Command) WithValues(values ...string) (Command, error) {
	for _, value := range values {
		if value == "" || value[0] == '-' {
			return Command{}, fmt.Errorf("%w: %q", ErrUnsafeValue, value)
		}
	}
	c.Args = append(slices.Clone(c.Args), values...)
	return c, nil
}

// Runner runs a command and waits until the program ends. No error means exit code 0.
type Runner interface {
	Run(ctx context.Context, c Command) error
}

// Exit is the error of a program that ended with an exit code other than 0.
type Exit struct {
	// Program is the name of the program. The whole command stands in the log.
	Program string
	Code    int
	// Said holds the last lines the program printed, where a Runner kept them. They are shown to the developer:
	// Mosaic never decides by them.
	Said string
}

func (e Exit) Error() string {
	return fmt.Sprintf("%s ended with exit code %d", e.Program, e.Code)
}

// Unwrap gives the kind of the error: a program that ended with an error is a step that failed.
func (e Exit) Unwrap() error {
	return fault.ErrFailed
}

// Code is the exit code an error of a Runner stands for: 0 for no error, the code of an Exit, and -1 for every
// other error.
func Code(err error) int {
	var exit Exit
	switch {
	case err == nil:
		return 0
	case errors.As(err, &exit):
		return exit.Code
	default:
		return -1
	}
}

// Asks runs a command that answers a question by its exit code: 0 says yes, 1 says no. Every other end is an
// error of the question itself.
func Asks(ctx context.Context, r Runner, c Command) (bool, error) {
	err := r.Run(ctx, c)
	switch Code(err) {
	case 0:
		return true, nil
	case 1:
		return false, nil
	default:
		return false, err
	}
}

// Output runs a command and returns what the program printed as its result, without the spaces and line breaks
// around it.
func Output(ctx context.Context, r Runner, c Command) (string, error) {
	var out bytes.Buffer
	c.Out = &out
	err := r.Run(ctx, c)
	return strings.TrimSpace(out.String()), err
}
