package stackcmd_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/agentic-software-engineers/mosaic/internal/cli"
	"github.com/agentic-software-engineers/mosaic/internal/cli/stackcmd"
	"github.com/agentic-software-engineers/mosaic/internal/stack"
)

func TestListWritesEveryStackOnALineOfItsOwn(t *testing.T) {
	var out bytes.Buffer
	group := stackcmd.New(&cli.App{Out: &out})
	group.SetArgs([]string{"list"})

	err := group.Execute()

	if want := strings.Join(stack.Names(), "\n") + "\n"; err != nil || out.String() != want {
		t.Errorf("stack list = %v with the output %q, want %q", err, out.String(), want)
	}
}

func TestListTakesNoFurtherWord(t *testing.T) {
	var out bytes.Buffer
	group := stackcmd.New(&cli.App{Out: &out})
	group.SetOut(&out)
	group.SetErr(&out)
	group.SetArgs([]string{"list", "laravel-php"})

	err := group.Execute()

	if want := `unknown command "laravel-php" for "stack list"`; err == nil || err.Error() != want {
		t.Errorf("stack list laravel-php = %v, want %q", err, want)
	}
}
