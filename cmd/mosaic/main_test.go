package main

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/agentic-software-engineers/mosaic/internal/commandtest"
)

// call runs mosaic with the given words over an empty data folder and hands back what it wrote and its exit code.
func call(t *testing.T, args ...string) (out, errOut string, code int) {
	t.Helper()
	t.Setenv("MOSAIC_HOME", t.TempDir())
	var stdout, stderr bytes.Buffer
	code = run(args, &stdout, &stderr, &commandtest.Fake{})
	return stdout.String(), stderr.String(), code
}

func TestRunCarriesOutACommand(t *testing.T) {
	out, errOut, code := call(t, "stack", "list")

	if out != "laravel-php\n" || errOut != "" || code != 0 {
		t.Errorf("mosaic stack list = %q, the error %q and the code %d, want the stack, no error and 0", out, errOut, code)
	}
}

func TestRunCalledAloneShowsTheGroups(t *testing.T) {
	out, errOut, code := call(t)

	if !strings.Contains(out, "stack ") || errOut != "" || code != 0 {
		t.Errorf("mosaic = %q, the error %q and the code %d, want the help with the group stack and 0", out, errOut, code)
	}
}

func TestRunShowsTheVersion(t *testing.T) {
	out, _, code := call(t, "--version")

	if out != "mosaic version dev\n" || code != 0 {
		t.Errorf("mosaic --version = %q and the code %d, want %q and 0", out, code, "mosaic version dev\n")
	}
}

func TestRunPrintsAnErrorOnceAndEndsWithOne(t *testing.T) {
	out, errOut, code := call(t, "stack", "lsit")

	if want := "✗ unknown command \"lsit\" for \"mosaic stack\"\n"; out != "" || errOut != want || code != 1 {
		t.Errorf("mosaic stack lsit = %q, the error %q and the code %d, want nothing, %q and 1", out, errOut, code, want)
	}
}

func TestRunRefusesADataFolderThatIsNoFullPath(t *testing.T) {
	t.Setenv("MOSAIC_HOME", "mosaic")
	var stdout, stderr bytes.Buffer

	code := run([]string{"stack", "list"}, &stdout, &stderr, &commandtest.Fake{})

	want := "✗ MOSAIC_HOME is a full path, from the root folder on: \"mosaic\"\n"
	if stdout.String() != "" || stderr.String() != want || code != 1 {
		t.Errorf("mosaic = %q, the error %q and the code %d, want nothing, %q and 1", stdout.String(), stderr.String(), code, want)
	}
}

func TestRunLeavesTheDataFolderAloneWhenNothingIsSaved(t *testing.T) {
	home := t.TempDir() + "/mosaic"
	t.Setenv("MOSAIC_HOME", home)
	var stdout, stderr bytes.Buffer

	code := run([]string{"stack", "list"}, &stdout, &stderr, &commandtest.Fake{})

	if _, err := os.Stat(home); code != 0 || !os.IsNotExist(err) {
		t.Errorf("mosaic stack list = the code %d and the data folder gives %v, want 0 and no folder", code, err)
	}
}

func TestRunMakesControlCharactersFromOutsideVisible(t *testing.T) {
	t.Setenv("MOSAIC_HOME", t.TempDir())
	var stdout, stderr bytes.Buffer
	steps := [][]string{
		{"project", "add", "shop", "--repo", "https://example.com/team/shop.git", "--host", "github", "--stack", "laravel-php"},
		{"issue", "add", "shop", "--title", "Evil\x1b[2Jtitle", "--description", "A page for notes."},
	}
	for _, step := range steps {
		if code := run(step, &stdout, &stderr, &commandtest.Fake{}); code != 0 {
			t.Fatalf("mosaic %v = the code %d and the error %q", step, code, stderr.String())
		}
	}
	stdout.Reset()

	listed := run([]string{"issue", "list", "shop"}, &stdout, &stderr, &commandtest.Fake{})
	missing := run([]string{"issue", "show", "shop\x1b[2J", "001"}, &stdout, &stderr, &commandtest.Fake{})

	if want := "001  entered  Evil\\x1b[2Jtitle\n"; listed != 0 || stdout.String() != want {
		t.Errorf("mosaic issue list = %q and the code %d, want %q and 0", stdout.String(), listed, want)
	}
	if missing != 1 || strings.Contains(stderr.String(), "\x1b") {
		t.Errorf("mosaic issue show = the error %q and the code %d, want an error without an escape character and 1", stderr.String(), missing)
	}
}
