package command_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/agentic-software-engineers/mosaic/internal/command"
)

func TestCommandReadsAsItIsTyped(t *testing.T) {
	c := command.Command{Name: "git", Args: []string{"clone", "--quiet", "repo"}}

	if got := c.String(); got != "git clone --quiet repo" {
		t.Errorf("String() = %q, want %q", got, "git clone --quiet repo")
	}
}

func TestCommandWithoutArgumentsIsItsName(t *testing.T) {
	c := command.Command{Name: "pwd"}

	if got := c.String(); got != "pwd" {
		t.Errorf("String() = %q, want %q", got, "pwd")
	}
}

func TestExitNamesTheCommandAndItsCode(t *testing.T) {
	err := command.Exit{Command: "docker compose up -d", Code: 1}

	if got, want := err.Error(), "docker compose up -d ended with exit code 1"; got != want {
		t.Errorf("Error() = %q, want %q", got, want)
	}
}

func TestCodeOfNoErrorIsZero(t *testing.T) {
	if got := command.Code(nil); got != 0 {
		t.Errorf("Code(nil) = %d, want 0", got)
	}
}

func TestCodeOfAnExitIsItsCode(t *testing.T) {
	err := command.Exit{Command: "bash build.sh", Code: 3}

	if got := command.Code(err); got != 3 {
		t.Errorf("Code(%v) = %d, want 3", err, got)
	}
}

func TestCodeLooksIntoAWrappedError(t *testing.T) {
	err := fmt.Errorf("build failed: %w", command.Exit{Command: "bash build.sh", Code: 3})

	if got := command.Code(err); got != 3 {
		t.Errorf("Code(%v) = %d, want 3", err, got)
	}
}

func TestCodeOfAnotherErrorIsMinusOne(t *testing.T) {
	err := errors.New("no such program")

	if got := command.Code(err); got != -1 {
		t.Errorf("Code(%v) = %d, want -1", err, got)
	}
}

// printer is a Runner that prints a text as the result of every command and ends with an error of its own.
type printer struct {
	text string
	err  error
}

func (p printer) Run(_ context.Context, c command.Command) error {
	_, _ = c.Out.Write([]byte(p.text))
	return p.err
}

func TestOutputReturnsWhatTheProgramPrinted(t *testing.T) {
	r := printer{text: "https://example.com/pull/7\n"}

	got, err := command.Output(t.Context(), r, command.Command{Name: "gh"})

	if want := "https://example.com/pull/7"; err != nil || got != want {
		t.Errorf("Output = %q, %v, want %q and no error", got, err, want)
	}
}

func TestOutputReturnsTheErrorOfTheProgram(t *testing.T) {
	failed := command.Exit{Command: "gh", Code: 1}
	r := printer{text: "partial\n", err: failed}

	got, err := command.Output(t.Context(), r, command.Command{Name: "gh"})

	if !errors.Is(err, failed) || got != "partial" {
		t.Errorf("Output = %q, %v, want %q and %v", got, err, "partial", failed)
	}
}
