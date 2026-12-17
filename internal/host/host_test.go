package host_test

import (
	"context"
	"errors"
	"os"
	"reflect"
	"testing"

	"github.com/agentic-software-engineers/mosaic/internal/command"
	"github.com/agentic-software-engineers/mosaic/internal/commandtest"
	"github.com/agentic-software-engineers/mosaic/internal/fault"
	"github.com/agentic-software-engineers/mosaic/internal/host"
)

// github is the kind of host the tests ask.
func github(t *testing.T) host.Host {
	t.Helper()
	h, err := host.Of("github")
	if err != nil {
		t.Fatalf("Of = %v", err)
	}
	return h
}

func TestNamesListsTheKindsMosaicHasAWayTo(t *testing.T) {
	names := host.Names()

	if want := []string{"github"}; !reflect.DeepEqual(names, want) {
		t.Errorf("Names = %v, want %v", names, want)
	}
	// The list handed out is a copy: changing it adds no kind.
	names[0] = "gitlab"
	if _, err := host.Of("gitlab"); !errors.Is(err, host.ErrNoHost) {
		t.Errorf("Of = %v after the handed-out list was changed, want %v", err, host.ErrNoHost)
	}
}

func TestOfFindsAKindByItsName(t *testing.T) {
	h, err := host.Of("github")

	if err != nil || h.Name != "github" {
		t.Errorf("Of = the host %q, %v, want github", h.Name, err)
	}
}

func TestOfRefusesWhatIsNoKindAndNamesTheKinds(t *testing.T) {
	for _, name := range []string{"", "gitlab", "gitea", "GitHub", "github.com", "my own server", "--upload-pack=x"} {
		_, err := host.Of(name)

		if want := "no such kind of Git host (the kinds are github)"; !errors.Is(err, host.ErrNoHost) || err.Error() != want {
			t.Errorf("name %q: Of = %v, want %q", name, err, want)
		}
	}
}

func TestCheckSignInAsksTheProgramOfTheHostForTheServer(t *testing.T) {
	machine := &commandtest.Fake{}

	err := github(t).CheckSignIn(t.Context(), machine, "example.com")

	if want := []string{"gh auth status --hostname example.com"}; err != nil || !reflect.DeepEqual(machine.Calls, want) {
		t.Errorf("CheckSignIn = %v after the commands %q, want %q", err, machine.Calls, want)
	}
}

func TestCheckSignInNamesAMissingSignInAndHowToSignIn(t *testing.T) {
	answers := map[string]commandtest.Answer{
		"the program is not signed in": commandtest.Fail(1),
		"the program is not installed": func(context.Context, command.Command) error { return os.ErrNotExist },
	}
	for name, answer := range answers {
		machine := &commandtest.Fake{}
		machine.On("gh auth status", answer)

		err := github(t).CheckSignIn(t.Context(), machine, "example.com")

		start := "the program of the Git host is not signed in to the host of the repo: sign in with gh auth login: "
		if !errors.Is(err, host.ErrSignIn) || len(err.Error()) <= len(start) || err.Error()[:len(start)] != start {
			t.Errorf("%s: CheckSignIn = %v, want an error that starts with %q", name, err, start)
		}
	}
}

func TestCheckSignInHandsBackAStopOfMosaicAsItIs(t *testing.T) {
	ctx, stop := context.WithCancel(t.Context())
	machine := &commandtest.Fake{}
	machine.On("gh auth status", func(ctx context.Context, _ command.Command) error {
		stop()
		return ctx.Err()
	})

	err := github(t).CheckSignIn(ctx, machine, "example.com")

	if !errors.Is(err, context.Canceled) || errors.Is(err, host.ErrSignIn) {
		t.Errorf("CheckSignIn = %v after a stop of Mosaic, want %v and not %v", err, context.Canceled, host.ErrSignIn)
	}
}

func TestCheckSignInRefusesAServerThatCouldBeReadAsAnOption(t *testing.T) {
	for _, server := range []string{"", "--web", "-h"} {
		machine := &commandtest.Fake{}

		err := github(t).CheckSignIn(t.Context(), machine, server)

		if !errors.Is(err, command.ErrUnsafeValue) || len(machine.Calls) != 0 {
			t.Errorf("server %q: CheckSignIn = %v after the commands %q, want %v and no command", server, err, machine.Calls, command.ErrUnsafeValue)
		}
	}
}

func TestAHostThatWasNotFoundByItsNameAnswersNothing(t *testing.T) {
	machine := &commandtest.Fake{}

	err := host.Host{Name: "github"}.CheckSignIn(t.Context(), machine, "example.com")

	if !errors.Is(err, host.ErrNoHost) || len(machine.Calls) != 0 {
		t.Errorf("CheckSignIn = %v after the commands %q, want %v and no command", err, machine.Calls, host.ErrNoHost)
	}
}

func TestGitLetsGitAskTheProgramOfTheHostForTheToken(t *testing.T) {
	git := github(t).Git("/work/shop", "push", "--quiet", "origin", "main")

	want := command.Command{
		Dir:  "/work/shop",
		Name: "git",
		Args: []string{"-c", "credential.helper=", "-c", "credential.helper=!gh auth git-credential", "push", "--quiet", "origin", "main"},
		Set:  []string{"GIT_TERMINAL_PROMPT=0"},
	}
	if !reflect.DeepEqual(git, want) {
		t.Errorf("Git = %+v, want %+v", git, want)
	}
}

func TestEveryErrorOfAHostHasItsKind(t *testing.T) {
	kinds := map[error]error{
		host.ErrNoHost: fault.ErrInvalid,
		host.ErrSignIn: fault.ErrUnavailable,
	}
	for err, kind := range kinds {
		if !errors.Is(err, kind) {
			t.Errorf("%q is not of the kind %q", err, kind)
		}
	}
}
