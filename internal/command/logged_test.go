package command_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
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

	if exit, ok := errors.AsType[command.Exit](err); !ok || exit.Command != "git clone" || command.Code(err) != 128 {
		t.Errorf("Run = %v, want the error of the program with its exit code 128", err)
	}
}

// chatty is a Runner that prints a text to the error writer of a command and ends with an error of its own.
type chatty struct {
	text string
	err  error
}

func (c chatty) Run(_ context.Context, cmd command.Command) error {
	if cmd.Err != nil {
		_, _ = cmd.Err.Write([]byte(c.text))
	}
	return c.err
}

func TestLoggedKeepsTheLastLinesOfAProgramThatFailed(t *testing.T) {
	var log bytes.Buffer
	text := "Cloning into 'shop'...\n\nremote: Not Found\n   \t\nfatal: repository 'https://example.com/team/shop.git/' not found\n"
	failed := command.Exit{Command: "git clone", Code: 128}

	err := command.Logged(chatty{text: "warning: an older line\n" + text, err: failed}, &log).Run(t.Context(), command.Command{Name: "git", Args: []string{"clone"}})

	want := "Cloning into 'shop'...\nremote: Not Found\nfatal: repository 'https://example.com/team/shop.git/' not found"
	exit, ok := errors.AsType[command.Exit](err)
	if !ok || exit.Said != want || exit.Code != 128 || exit.Command != "git clone" {
		t.Errorf("Run = %+v, want the exit of git clone with the code 128 and its last three lines %q", err, want)
	}
	if exit.Error() != "git clone ended with exit code 128" {
		t.Errorf("the error reads %q, want one line without what the program printed", exit.Error())
	}
	if log.String() != "\n$ git clone\nwarning: an older line\n"+text {
		t.Errorf("the log reads %q, want everything the program printed", log.String())
	}
}

func TestLoggedCutsALastLineThatIsTooLong(t *testing.T) {
	var log bytes.Buffer
	failed := command.Exit{Command: "docker build", Code: 1}

	err := command.Logged(chatty{text: strings.Repeat("ä", 201) + "\n", err: failed}, &log).Run(t.Context(), command.Command{Name: "docker"})

	exit, _ := errors.AsType[command.Exit](err)
	if want := strings.Repeat("ä", 199) + "…"; exit.Said != want {
		t.Errorf("the kept line has %d characters, want 200 with a mark at its end", len([]rune(exit.Said)))
	}
}

func TestLoggedKeepsTheEndOfAProgramThatPrintsVeryMuch(t *testing.T) {
	var log bytes.Buffer
	failed := command.Exit{Command: "docker build", Code: 1}
	text := strings.Repeat("a line of the build\n", 5000) + "ERROR: failed to solve\n"

	err := command.Logged(chatty{text: text, err: failed}, &log).Run(t.Context(), command.Command{Name: "docker"})

	exit, _ := errors.AsType[command.Exit](err)
	if want := "a line of the build\na line of the build\nERROR: failed to solve"; exit.Said != want {
		t.Errorf("the kept lines are %q, want %q", exit.Said, want)
	}
}

func TestLoggedKeepsOnlyWhatWentIntoTheLog(t *testing.T) {
	var log, out bytes.Buffer
	failed := command.Exit{Command: "gh pr view", Code: 1}
	c := command.Command{Name: "gh", Args: []string{"pr", "view"}, Out: &out}

	err := command.Logged(talker{err: failed}, &log).Run(t.Context(), c)

	exit, _ := errors.AsType[command.Exit](err)
	if exit.Said != "a warning" || out.String() != "cloned\n" {
		t.Errorf("the kept lines are %q and the command got %q, want only what the program wrote as an error kept", exit.Said, out.String())
	}
}

func TestLoggedHandsBackAnExitThatAnotherErrorWrapsAsItIs(t *testing.T) {
	var log bytes.Buffer
	wrapped := fmt.Errorf("the host refused: %w", command.Exit{Command: "git push", Code: 128})

	err := command.Logged(chatty{text: "remote: denied\n", err: wrapped}, &log).Run(t.Context(), command.Command{Name: "git"})

	if err.Error() != "the host refused: git push ended with exit code 128" || command.Code(err) != 128 {
		t.Errorf("Run = %v, want the wrapping error as it was, with the exit code 128", err)
	}
}

func TestLoggedKeepsNoLinesForAnErrorThatIsNoExit(t *testing.T) {
	var log bytes.Buffer

	missing := command.Logged(chatty{text: "x\n", err: os.ErrNotExist}, &log).Run(t.Context(), command.Command{Name: "gh"})
	fine := command.Logged(chatty{text: "x\n"}, &log).Run(t.Context(), command.Command{Name: "gh"})

	if !errors.Is(missing, os.ErrNotExist) || fine != nil {
		t.Errorf("Run = %v for a program that is missing and %v for one that succeeds, want %v and no error", missing, fine, os.ErrNotExist)
	}
	if _, ok := errors.AsType[command.Exit](missing); ok {
		t.Errorf("Run = %v, want no exit made out of another error", missing)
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
