package command_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/agentic-software-engineers/mosaic/internal/command"
)

func TestRunReturnsNoErrorForExitCodeZero(t *testing.T) {
	c := command.Command{Name: "sh", Args: []string{"-c", "exit 0"}}

	if err := (command.System{}).Run(t.Context(), c); err != nil {
		t.Errorf("Run = %v, want no error", err)
	}
}

func TestRunReturnsTheExitCodeOfTheProgram(t *testing.T) {
	c := command.Command{Name: "sh", Args: []string{"-c", "exit 3"}}

	err := command.System{}.Run(t.Context(), c)

	if got := command.Code(err); got != 3 {
		t.Errorf("Code(%v) = %d, want 3", err, got)
	}
}

func TestRunReturnsAnotherErrorForAProgramThatIsMissing(t *testing.T) {
	c := command.Command{Name: "mosaic-no-such-program"}

	err := command.System{}.Run(t.Context(), c)

	if got := command.Code(err); got != -1 {
		t.Errorf("Code(%v) = %d, want -1", err, got)
	}
}

func TestRunStartsTheProgramInItsFolder(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// The shell ends with 0 only when the folder it runs in is the one given as $0
	c := command.Command{Dir: dir, Name: "sh", Args: []string{"-c", `test "$(pwd -P)" = "$0"`, dir}}

	if err := (command.System{}).Run(t.Context(), c); err != nil {
		t.Errorf("Run = %v, want the program to run in %s", err, dir)
	}
}

func TestRunPassesOnWhatTheProgramPrints(t *testing.T) {
	var out, errs bytes.Buffer
	c := command.Command{Name: "sh", Args: []string{"-c", "echo result; echo message >&2"}, Out: &out, Err: &errs}

	err := command.System{}.Run(t.Context(), c)

	if err != nil || out.String() != "result\n" || errs.String() != "message\n" {
		t.Errorf("Run = %v with %q in Out and %q in Err, want no error with %q and %q",
			err, out.String(), errs.String(), "result\n", "message\n")
	}
}

func TestRunGivesTheProgramItsInput(t *testing.T) {
	var out bytes.Buffer
	c := command.Command{Name: "sh", Args: []string{"-c", "cat"}, In: strings.NewReader("a page for notes\n"), Out: &out}

	if err := (command.System{}).Run(t.Context(), c); err != nil || out.String() != "a page for notes\n" {
		t.Errorf("Run = %v and the program printed %q, want its input handed back", err, out.String())
	}
}

func TestRunGivesAProgramWithoutInputNothingToRead(t *testing.T) {
	var out bytes.Buffer
	c := command.Command{Name: "sh", Args: []string{"-c", "cat; echo end"}, Out: &out}

	if err := (command.System{}).Run(t.Context(), c); err != nil || out.String() != "end\n" {
		t.Errorf("Run = %v and the program printed %q, want it to read nothing and go on", err, out.String())
	}
}

func TestRunDropsWhatHasNoWriter(t *testing.T) {
	c := command.Command{Name: "sh", Args: []string{"-c", "echo result; echo message >&2"}}

	if err := (command.System{}).Run(t.Context(), c); err != nil {
		t.Errorf("Run = %v, want no error", err)
	}
}

func TestRunKeepsTheUnsetVariablesFromTheProgram(t *testing.T) {
	t.Setenv("MOSAIC_TEST_KEY", "secret")
	t.Setenv("MOSAIC_TEST_OTHER", "kept")
	var out bytes.Buffer
	c := command.Command{
		Name:  "sh",
		Args:  []string{"-c", `echo "${MOSAIC_TEST_KEY:-gone} ${MOSAIC_TEST_OTHER:-gone}"`},
		Unset: []string{"MOSAIC_TEST_KEY"},
		Out:   &out,
	}

	err := command.System{}.Run(t.Context(), c)

	if want := "gone kept\n"; err != nil || out.String() != want {
		t.Errorf("Run = %v with %q, want no error with %q", err, out.String(), want)
	}
}

func TestRunStopsTheProgramWhenTheContextEnds(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	c := command.Command{Name: "sleep", Args: []string{"5"}}
	start := time.Now()

	err := command.System{}.Run(ctx, c)

	if !errors.Is(err, context.DeadlineExceeded) || time.Since(start) > 2*time.Second {
		t.Errorf("Run = %v after %s, want the deadline of the context after about 100ms", err, time.Since(start))
	}
}

func TestRunStopsWhatTheProgramStarted(t *testing.T) {
	mark := filepath.Join(t.TempDir(), "survived")
	ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()
	// The script starts a second shell, which writes the mark after a second if it is still alive
	script := `sh -c 'sleep 1; touch "$0"' "` + mark + `" & wait`

	err := command.System{}.Run(ctx, command.Command{Name: "sh", Args: []string{"-c", script}})

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Run = %v, want the deadline of the context", err)
	}
	time.Sleep(1200 * time.Millisecond)
	if _, err := os.Stat(mark); err == nil {
		t.Error("the program the script started lived on")
	}
}

func TestRunGivesTheProgramTheVariablesOfTheCommand(t *testing.T) {
	t.Setenv("MOSAIC_TEST_OTHER", "kept")
	var out bytes.Buffer
	c := command.Command{
		Name: "sh",
		Args: []string{"-c", `echo "${MOSAIC_TEST_NEW:-missing} ${MOSAIC_TEST_OTHER:-missing}"`},
		Set:  []string{"MOSAIC_TEST_NEW=fresh"},
		Out:  &out,
	}

	err := command.System{}.Run(t.Context(), c)

	if want := "fresh kept\n"; err != nil || out.String() != want {
		t.Errorf("Run = %v with %q, want no error with %q", err, out.String(), want)
	}
}

func TestRunPutsAVariableOfTheCommandOverTheOneOfTheEnvironment(t *testing.T) {
	t.Setenv("MOSAIC_TEST_KEY", "old")
	var out bytes.Buffer
	c := command.Command{
		Name:  "sh",
		Args:  []string{"-c", `echo "$MOSAIC_TEST_KEY $MOSAIC_TEST_BOTH"`},
		Unset: []string{"MOSAIC_TEST_BOTH"},
		Set:   []string{"MOSAIC_TEST_KEY=new", "MOSAIC_TEST_BOTH=set"},
		Out:   &out,
	}

	err := command.System{}.Run(t.Context(), c)

	if want := "new set\n"; err != nil || out.String() != want {
		t.Errorf("Run = %v with %q, want no error with %q", err, out.String(), want)
	}
}
