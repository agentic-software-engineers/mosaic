package command_test

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"github.com/agentic-software-engineers/mosaic/internal/command"
)

// talker is a Runner that prints one line to each writer of a command and ends with an error of its own.
type talker struct {
	err error
}

func (t talker) Run(_ context.Context, c command.Command) error {
	if c.Out != nil {
		_, _ = c.Out.Write([]byte("cloned\n"))
	}
	if c.Err != nil {
		_, _ = c.Err.Write([]byte("a warning\n"))
	}
	return t.err
}

func TestLoggedWritesTheCommandAndWhatItPrintsIntoTheLog(t *testing.T) {
	var log bytes.Buffer
	c := command.Command{Dir: "/work", Name: "git", Args: []string{"clone", "--quiet", "https://example.com/team/shop.git"}}

	err := command.Logged(talker{}, &log).Run(t.Context(), c)

	want := "\n$ git clone --quiet https://example.com/team/shop.git\ncloned\na warning\n"
	if err != nil || log.String() != want {
		t.Errorf("Run = %v with the log %q, want %q", err, log.String(), want)
	}
}

func TestLoggedLeavesAWriterOfTheCommandAlone(t *testing.T) {
	var log, out bytes.Buffer
	c := command.Command{Name: "gh", Args: []string{"pr", "view"}, Out: &out}

	err := command.Logged(talker{}, &log).Run(t.Context(), c)

	if err != nil || out.String() != "cloned\n" || log.String() != "\n$ gh pr view\na warning\n" {
		t.Errorf("Run = %v with %q for the command and the log %q, want the result at the command and the rest in the log", err, out.String(), log.String())
	}
}

func TestLoggedHandsBackTheErrorOfTheProgram(t *testing.T) {
	var log bytes.Buffer
	failed := command.Exit{Command: "git clone", Code: 128}

	err := command.Logged(talker{err: failed}, &log).Run(t.Context(), command.Command{Name: "git", Args: []string{"clone"}})

	if !errors.Is(err, failed) || command.Code(err) != 128 {
		t.Errorf("Run = %v, want the error of the program with its exit code 128", err)
	}
}

// full is a writer that takes nothing.
type full struct{}

func (full) Write([]byte) (int, error) {
	return 0, errors.ErrUnsupported
}

// counter is a Runner that counts the commands it runs.
type counter struct {
	runs *int
}

func (c counter) Run(context.Context, command.Command) error {
	*c.runs++
	return nil
}

func TestLoggedRunsNoCommandItCannotWriteDown(t *testing.T) {
	runs := 0

	err := command.Logged(counter{&runs}, full{}).Run(t.Context(), command.Command{Name: "git"})

	if !errors.Is(err, errors.ErrUnsupported) || runs != 0 {
		t.Errorf("Run = %v after %d commands, want the failure of the log and no command run", err, runs)
	}
}
