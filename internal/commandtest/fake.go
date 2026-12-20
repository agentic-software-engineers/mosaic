// Package commandtest stands in for the programs of the machine in tests: it records the commands Mosaic runs and
// answers them the way a test says.
package commandtest

import (
	"context"
	"os"
	"path/filepath"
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

// What the programs of a machine answer on which a whole run goes well.
const (
	// Account is what the program of the Git host prints about the account of its sign-in: its number, its name
	// and the name it shows.
	Account = "12345\nshop-dev\nShop Developer\n"
	// Commit is the commit Git names as the one a repo stands at.
	Commit = "0123456789abcdef0123456789abcdef01234567"
	// PullRequest is the address the program of the Git host prints for the pull request it opened.
	PullRequest = "https://example.com/team/shop/pull/7"
)

// Machine is a stand-in for the programs of a machine on which a whole run goes well: the Git host names the
// account of its sign-in and the address of the pull request it opens, and Git names the commit of the repo and
// writes the bundle it packs.
func Machine() *Fake {
	machine := &Fake{}
	machine.On("gh api", Print(Account))
	machine.On("gh pr create", Print(PullRequest+"\n"))
	machine.On("git rev-parse --verify HEAD", Print(Commit+"\n"))
	machine.On("git bundle create", Pack("the commits of the branch"))
	return machine
}

// Pack is the answer of git bundle create: it writes a bundle of the given content to the file the command
// names, and makes the folder above it.
func Pack(content string) Answer {
	return func(_ context.Context, c command.Command) error {
		// git bundle create --quiet <file> <what to pack>
		file := c.Args[len(c.Args)-2]
		if err := os.MkdirAll(filepath.Dir(file), 0o750); err != nil {
			return err
		}
		return os.WriteFile(file, []byte(content), 0o600)
	}
}

// SignedIn is the environment of a machine that holds a sign-in of the coding agent and names no certificates of
// its own.
func SignedIn(name string) string {
	return map[string]string{"CLAUDE_CODE_OAUTH_TOKEN": "a-placeholder"}[name]
}
