package host_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/agentic-software-engineers/mosaic/internal/command"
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
	}
	for err, kind := range kinds {
		if !errors.Is(err, kind) {
			t.Errorf("%q is not of the kind %q", err, kind)
		}
	}
}
