// Package commandtest stands in for the programs of the machine in tests: it records the commands Mosaic runs and
// answers them the way a test says.
package commandtest

import (
	"context"
	"slices"
	"strings"

	"github.com/agentic-software-engineers/mosaic/internal/command"
)

// Answer is what a command does in a test: it may write files, print through the writers of the command, and
// fail. No answer means the command succeeds and does nothing.
type Answer func(ctx context.Context, c command.Command) error

// Fake is a Runner that starts no program.
type Fake struct {
	// Calls lists the commands that ran, each as it would be typed.
	Calls []string
	// Commands lists the same commands in full.
	Commands []command.Command
	rules    []rule
}

type rule struct {
	start  string
	answer Answer
}

// On answers every command that starts with the given text. Among several answers that fit, the one added last
// wins, so a test can replace what its setup prepared. A command nobody answers succeeds and does nothing.
func (f *Fake) On(start string, answer Answer) {
	f.rules = append(f.rules, rule{start: start, answer: answer})
}

// Run records the command and answers it.
func (f *Fake) Run(ctx context.Context, c command.Command) error {
	f.Calls = append(f.Calls, c.String())
	f.Commands = append(f.Commands, c)
	for _, rule := range slices.Backward(f.rules) {
		if strings.HasPrefix(c.String(), rule.start) {
			if rule.answer == nil {
				return nil
			}
			return rule.answer(ctx, c)
		}
	}
	return nil
}

// Print is the answer of a command that prints the given text and succeeds.
func Print(text string) Answer {
	return func(_ context.Context, c command.Command) error {
		if c.Out == nil {
			return nil
		}
		_, err := c.Out.Write([]byte(text))
		return err
	}
}

// Fail is the answer of a command that ends with the given exit code.
func Fail(code int) Answer {
	return func(_ context.Context, c command.Command) error {
		return command.Exit{Command: c.String(), Code: code}
	}
}
