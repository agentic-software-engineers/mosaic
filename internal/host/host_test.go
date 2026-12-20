package host_test

import (
	"errors"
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

func TestAccountAsksTheProgramOfTheHostWhomTheSignInBelongsTo(t *testing.T) {
	machine := &commandtest.Fake{}
	machine.On("gh api", commandtest.Print(commandtest.Account))

	account, err := github(t).Account(t.Context(), machine, "https://github.com/team/shop.git")

	want := host.Account{Name: "Shop Developer", Email: "12345+shop-dev@users.noreply.github.com"}
	if err != nil || account != want {
		t.Errorf("Account = %+v, %v, want %+v", account, err, want)
	}
	if asked := "gh api --hostname github.com user --jq .id, .login, (.name // .login)"; !reflect.DeepEqual(machine.Calls, []string{asked}) {
		t.Errorf("the commands were %q, want only %q", machine.Calls, asked)
	}
}

func TestAccountTakesTheNameOfTheAccountWhereTheShownNameIsNotPlain(t *testing.T) {
	for _, shown := range []string{"O'Brien", "$(reboot)", "a\tb", " Shop", "'; rm -rf /", "Shop #1"} {
		machine := &commandtest.Fake{}
		machine.On("gh api", commandtest.Print("12345\nshop-dev\n"+shown+"\n"))

		account, err := github(t).Account(t.Context(), machine, "https://github.com/team/shop.git")

		if err != nil || account.Name != "shop-dev" {
			t.Errorf("for the shown name %q: Account = %+v, %v, want the name shop-dev", shown, account, err)
		}
	}
}

func TestAccountRefusesAnAnswerThatNamesNoAccount(t *testing.T) {
	answers := map[string]string{
		"nothing":                          "",
		"two lines":                        "12345\nshop-dev\n",
		"four lines":                       "12345\nshop-dev\nShop\nmore\n",
		"a number that is none":            "12 345\nshop-dev\nShop\n",
		"an account name with a space":     "12345\nshop dev\nShop\n",
		"an account name that is a switch": "12345\n--force\nShop\n",
	}
	for name, answer := range answers {
		machine := &commandtest.Fake{}
		machine.On("gh api", commandtest.Print(answer))

		account, err := github(t).Account(t.Context(), machine, "https://github.com/team/shop.git")

		if !errors.Is(err, host.ErrAccount) || account != (host.Account{}) {
			t.Errorf("%s: Account = %+v, %v, want %v and no account", name, account, err, host.ErrAccount)
		}
	}
}

func TestAccountRefusesARepoThatNamesNoServerAndHandsBackAFailureOfTheProgram(t *testing.T) {
	machine := &commandtest.Fake{}

	for _, repo := range []string{"--paginate", "https://--paginate/team/shop.git", "https://[::1/team/shop.git", ""} {
		if _, err := github(t).Account(t.Context(), machine, repo); !errors.Is(err, host.ErrAccount) {
			t.Errorf("for the repo %q: Account = %v, want %v", repo, err, host.ErrAccount)
		}
	}
	_, kind := host.Host{}.Account(t.Context(), machine, "https://github.com/team/shop.git")

	if !errors.Is(kind, host.ErrNoHost) || len(machine.Calls) != 0 {
		t.Errorf("Account = %v after the commands %q, want %v and no command", kind, machine.Calls, host.ErrNoHost)
	}
	machine.On("gh api", commandtest.Fail(4))
	if _, err := github(t).Account(t.Context(), machine, "https://github.com/team/shop.git"); command.Code(err) != 4 {
		t.Errorf("Account = %v, want the exit code 4 of gh", err)
	}
}

func TestPullRequestAsksTheProgramOfTheHostToOpenOneForTheBranchAtTheRepoOfTheProject(t *testing.T) {
	c, err := github(t).PullRequest("/work/shop/repo", "https://github.com/team/shop.git", "feat/notes", "--web", "/store/issue.md")

	// A title that looks like a switch stays the title.
	want := "gh pr create --repo github.com/team/shop --head feat/notes --title=--web --body-file /store/issue.md"
	if err != nil || c.String() != want || c.Dir != "/work/shop/repo" {
		t.Errorf("PullRequest = %q in %q, %v, want %q in the repo", c, c.Dir, err, want)
	}
}

func TestPullRequestNamesTheRepoOfEveryFormOfAnAddress(t *testing.T) {
	for address, want := range map[string]string{
		"https://github.com/team/shop.git":     "github.com/team/shop",
		"https://github.com/team/shop":         "github.com/team/shop",
		"https://github.com/team/shop/":        "github.com/team/shop",
		"https://git.example.com/Team/my.shop": "git.example.com/Team/my.shop",
		"https://github.com:443/team/shop.git": "github.com/team/shop",
	} {
		c, err := github(t).PullRequest("/work/shop/repo", address, "feat/notes", "Notes", "/store/issue.md")
		if err != nil || c.Args[3] != want {
			t.Errorf("PullRequest for %q names %q, %v, want %q", address, c.Args, err, want)
		}
	}
}

func TestPullRequestRefusesAnAddressThatNamesNoOwnerAndRepo(t *testing.T) {
	for _, address := range []string{
		"https://github.com/shop.git",
		"https://github.com/team/shop/tree/main",
		"https://github.com/team/../shop",
		"https://GitHub.com/team/shop.git",
		"https://github.com",
		"://",
	} {
		if _, err := github(t).PullRequest("/work/shop/repo", address, "feat/notes", "Notes", "/store/issue.md"); !errors.Is(err, host.ErrRepo) {
			t.Errorf("PullRequest for %q = %v, want %v", address, err, host.ErrRepo)
		}
	}
}

func TestEveryErrorOfAHostHasItsKind(t *testing.T) {
	kinds := map[error]error{
		host.ErrNoHost:  fault.ErrInvalid,
		host.ErrRepo:    fault.ErrInvalid,
		host.ErrAccount: fault.ErrFailed,
	}
	for err, kind := range kinds {
		if !errors.Is(err, kind) {
			t.Errorf("%q is not of the kind %q", err, kind)
		}
	}
}
