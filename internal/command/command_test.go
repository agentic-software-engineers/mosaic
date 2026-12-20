package command_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"reflect"
	"testing"

	"github.com/agentic-software-engineers/mosaic/internal/command"
	"github.com/agentic-software-engineers/mosaic/internal/fault"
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

func TestExitIsOfTheKindFailed(t *testing.T) {
	err := fmt.Errorf("Clone the repo: %w", command.Exit{Command: "git clone", Code: 128})

	if !errors.Is(err, fault.ErrFailed) {
		t.Errorf("%q is not of the kind %q", err, fault.ErrFailed)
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

func TestAsksReadsTheExitCodeAsYesOrNo(t *testing.T) {
	broken := errors.New("the program is not installed")
	cases := []struct {
		name   string
		answer error
		want   bool
		failed error
	}{
		{"the exit code 0", nil, true, nil},
		{"the exit code 1", command.Exit{Command: "git", Code: 1}, false, nil},
		{"another exit code", command.Exit{Command: "git", Code: 128}, false, command.Exit{Command: "git", Code: 128}},
		{"a program that did not run", broken, false, broken},
	}
	for _, c := range cases {
		got, err := command.Asks(t.Context(), printer{err: c.answer}, command.Command{Name: "git", Out: io.Discard})

		if got != c.want || !errors.Is(err, c.failed) || (c.failed == nil && err != nil) {
			t.Errorf("%s: Asks = %v, %v, want %v and the error %v", c.name, got, err, c.want, c.failed)
		}
	}
}

func TestWithValuesAddsTheValuesBehindTheArguments(t *testing.T) {
	clone := command.Command{Name: "git", Args: []string{"clone", "--quiet"}}

	c, err := clone.WithValues("https://example.com/team/shop.git", "/work/shop")

	if want := "git clone --quiet https://example.com/team/shop.git /work/shop"; err != nil || c.String() != want {
		t.Errorf("WithValues = %q, %v, want %q", c.String(), err, want)
	}
	if want := []string{"clone", "--quiet"}; !reflect.DeepEqual(clone.Args, want) {
		t.Errorf("the command the values were added to has the arguments %v, want it unchanged with %v", clone.Args, want)
	}
}

func TestWithValuesRefusesWhatAProgramWouldReadAsASwitch(t *testing.T) {
	clone := command.Command{Name: "git", Args: []string{"clone", "--quiet"}}

	for _, value := range []string{"--upload-pack=touch /tmp/x", "-q", "-", ""} {
		c, err := clone.WithValues("https://example.com/team/shop.git", value)

		if !errors.Is(err, command.ErrUnsafeValue) || !errors.Is(err, fault.ErrInvalid) || c.Name != "" {
			t.Errorf("value %q: WithValues = %q, %v, want no command and %v", value, c.String(), err, command.ErrUnsafeValue)
		}
	}
}

func TestWithValuesTakesAHyphenInsideAValue(t *testing.T) {
	c, err := command.Command{Name: "git", Args: []string{"switch"}}.WithValues("mosaic/feat/001-notes")

	if err != nil || c.String() != "git switch mosaic/feat/001-notes" {
		t.Errorf("WithValues = %q, %v, want the value accepted", c.String(), err)
	}
}
