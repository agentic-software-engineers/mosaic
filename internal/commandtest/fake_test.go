package commandtest_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/agentic-software-engineers/mosaic/internal/command"
	"github.com/agentic-software-engineers/mosaic/internal/commandtest"
)

func TestFakeRecordsEveryCommandAndStartsNoProgram(t *testing.T) {
	fake := &commandtest.Fake{}
	clone := command.Command{Dir: "/work", Name: "git", Args: []string{"clone", "https://example.com/team/shop.git"}, Set: []string{"GIT_TERMINAL_PROMPT=0"}}

	first := fake.Run(t.Context(), clone)
	second := fake.Run(t.Context(), command.Command{Name: "no-such-program-on-this-machine"})

	if first != nil || second != nil {
		t.Fatalf("Run = %v and %v, want a command nobody answers to succeed", first, second)
	}
	if want := []string{"git clone https://example.com/team/shop.git", "no-such-program-on-this-machine"}; !reflect.DeepEqual(fake.Calls, want) {
		t.Errorf("Calls = %v, want %v", fake.Calls, want)
	}
	if len(fake.Commands) != 2 || fake.Commands[0].Dir != "/work" || !reflect.DeepEqual(fake.Commands[0].Set, clone.Set) {
		t.Errorf("Commands = %+v, want the two commands in full", fake.Commands)
	}
}

func TestFakeAnswersACommandByItsStart(t *testing.T) {
	fake := &commandtest.Fake{}
	fake.On("git clone", commandtest.Fail(128))

	clone := fake.Run(t.Context(), command.Command{Name: "git", Args: []string{"clone", "https://example.com/team/shop.git"}})
	push := fake.Run(t.Context(), command.Command{Name: "git", Args: []string{"push"}})

	if command.Code(clone) != 128 || push != nil {
		t.Errorf("Run = %v for the clone and %v for the push, want the exit code 128 and no error", clone, push)
	}
}

func TestFakeLetsTheLastAnswerWin(t *testing.T) {
	fake := &commandtest.Fake{}
	fake.On("docker", commandtest.Fail(1))
	fake.On("docker image inspect", commandtest.Fail(7))
	fake.On("docker image", nil)

	inspect := fake.Run(t.Context(), command.Command{Name: "docker", Args: []string{"image", "inspect", "mosaic-shop"}})
	build := fake.Run(t.Context(), command.Command{Name: "docker", Args: []string{"build", "."}})

	if inspect != nil || command.Code(build) != 1 {
		t.Errorf("Run = %v for the image and %v for the build, want the answer added last for each", inspect, build)
	}
}

func TestPrintWritesThroughTheCommandAndFailEndsWithACode(t *testing.T) {
	var out bytes.Buffer
	fake := &commandtest.Fake{}
	fake.On("gh pr view", commandtest.Print("https://example.com/team/shop/pull/7\n"))

	withWriter := fake.Run(t.Context(), command.Command{Name: "gh", Args: []string{"pr", "view"}, Out: &out})
	withoutWriter := fake.Run(t.Context(), command.Command{Name: "gh", Args: []string{"pr", "view"}})
	failed := commandtest.Fail(3)(t.Context(), command.Command{Name: "bash", Args: []string{"build.sh"}})

	if withWriter != nil || withoutWriter != nil || out.String() != "https://example.com/team/shop/pull/7\n" {
		t.Errorf("Run = %v and %v with %q, want the text at the writer and no error without one", withWriter, withoutWriter, out.String())
	}
	if exit, ok := errors.AsType[command.Exit](failed); !ok || exit.Code != 3 || exit.Command != "bash build.sh" {
		t.Errorf("Fail = %v, want an exit of bash build.sh with the code 3", failed)
	}
}

func TestAnAnswerSeesTheCommandAndCanActForTheProgram(t *testing.T) {
	fake := &commandtest.Fake{}
	seen := ""
	fake.On("git clone", func(_ context.Context, c command.Command) error {
		seen = c.Args[len(c.Args)-1]
		return nil
	})

	err := fake.Run(t.Context(), command.Command{Name: "git", Args: []string{"clone", "https://example.com/team/shop.git", "/work/shop"}})

	if err != nil || seen != "/work/shop" {
		t.Errorf("Run = %v and the answer saw %q, want it to see the folder /work/shop", err, seen)
	}
}

func TestMachineAnswersWhatAWholeRunAsks(t *testing.T) {
	machine := commandtest.Machine()
	asks := map[string]string{
		"gh":  commandtest.Account,
		"git": commandtest.Commit + "\n",
	}
	for name, want := range asks {
		args := map[string][]string{"gh": {"api", "user"}, "git": {"rev-parse", "--verify", "HEAD"}}[name]
		var out bytes.Buffer

		err := machine.Run(t.Context(), command.Command{Name: name, Args: args, Out: &out})

		if err != nil || out.String() != want {
			t.Errorf("%s %v = %q, %v, want %q", name, args, out.String(), err, want)
		}
	}
	var out bytes.Buffer
	if err := machine.Run(t.Context(), command.Command{Name: "gh", Args: []string{"pr", "create"}, Out: &out}); err != nil || out.String() != commandtest.PullRequest+"\n" {
		t.Errorf("gh pr create = %q, %v, want the address of the pull request", out.String(), err)
	}
}

func TestPackWritesTheBundleGitIsAskedFor(t *testing.T) {
	file := filepath.Join(t.TempDir(), "stack", "in.bundle")
	pack := command.Command{Name: "git", Args: []string{"bundle", "create", "--quiet", file, "feat/notes"}}

	err := commandtest.Pack("the commits")(t.Context(), pack)

	if got, read := os.ReadFile(file); err != nil || read != nil || string(got) != "the commits" {
		t.Errorf("Pack = %v and the bundle reads %q, %v, want the content in the file the command names", err, got, read)
	}
}

func TestSignedInHoldsASignInOfTheAgentAndNoCertificates(t *testing.T) {
	if commandtest.SignedIn("CLAUDE_CODE_OAUTH_TOKEN") == "" || commandtest.SignedIn("NODE_EXTRA_CA_CERTS") != "" {
		t.Errorf("SignedIn = %q for the sign-in and %q for the certificates, want a value and none",
			commandtest.SignedIn("CLAUDE_CODE_OAUTH_TOKEN"), commandtest.SignedIn("NODE_EXTRA_CA_CERTS"))
	}
}
