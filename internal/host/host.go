// Package host is the Git host a project lies at. Every kind of host has a program of its own that holds the
// sign-in: Git gets its token from there.
package host

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/agentic-software-engineers/mosaic/internal/command"
	"github.com/agentic-software-engineers/mosaic/internal/fault"
)

// ErrNoHost is the error for a kind of Git host Mosaic has no way to.
var ErrNoHost = fault.Invalid("no such kind of Git host")

// ErrRepo is the error for a repo address that does not name a server, an owner and a repo.
var ErrRepo = fault.Invalid("a repo address names its server, its owner and its repo, such as https://github.com/team/shop.git")

// ErrAccount is the error for an answer of the host that does not name the account of its sign-in.
var ErrAccount = fault.Failed("the Git host did not say whom its sign-in belongs to")

var (
	accountID    = regexp.MustCompile(`^[0-9]{1,20}$`)
	accountLogin = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,38}$`)
	// A name of letters, digits, spaces, dots, hyphens and underscores: one that needs no quoting anywhere.
	accountName = regexp.MustCompile(`^[\p{L}\p{N}][\p{L}\p{N} ._-]{0,99}$`)
	serverName  = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{0,252}$`)
	// The owner and the name of a repo, as they stand in the path of its address.
	ownerAndName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,38}/[A-Za-z0-9_][A-Za-z0-9._-]{0,99}$`)
)

// Account is whom a sign-in at a Git host belongs to, as the name and the address a commit carries.
type Account struct {
	Name  string
	Email string
}

// Host is one kind of Git host. Of finds it by its name: a Host made any other way answers nothing.
type Host struct {
	// Name is the kind as a project names it.
	Name string
	// program is the command line program of the host. It holds the sign-in.
	program string
}

// hosts are the kinds of Git host Mosaic has a way to, in the order of their names.
var hosts = []Host{
	{Name: "github", program: "gh"},
}

// Names lists the kinds of Git host a project can name.
func Names() []string {
	names := make([]string, len(hosts))
	for i, h := range hosts {
		names[i] = h.Name
	}
	return names
}

// Of finds the kind of Git host of the given name.
func Of(name string) (Host, error) {
	for _, h := range hosts {
		if h.Name == name {
			return h, nil
		}
	}
	return Host{}, fmt.Errorf("%w (the kinds are %s)", ErrNoHost, strings.Join(Names(), ", "))
}

// Git is a command of Git that talks to the host. Git asks the program of the host for the token, for this one
// command only: nothing is written into the Git settings of the user.
func (h Host) Git(dir string, args ...string) command.Command {
	// The empty helper drops every helper the user has set, so only the program of the host answers.
	token := []string{"-c", "credential.helper=", "-c", "credential.helper=!" + h.program + " auth git-credential"}
	return command.Command{
		Dir:  dir,
		Name: "git",
		Args: append(token, args...),
		// Without a sign-in Git fails, it never asks in the terminal.
		Set: []string{"GIT_TERMINAL_PROMPT=0"},
	}
}

// Account asks the host of the given repo whom its sign-in belongs to. The name is the one the account shows, or
// the name of the account itself where that one is missing or not plain. The address is the one the host gives
// every account for its commits: <number>+<account>@users.noreply.<server>.
func (h Host) Account(ctx context.Context, r command.Runner, repo string) (Account, error) {
	if h.program == "" {
		return Account{}, ErrNoHost
	}
	address, err := url.Parse(repo)
	if err != nil {
		return Account{}, fmt.Errorf("%w: %q is no address", ErrAccount, repo)
	}
	server := address.Hostname()
	if !serverName.MatchString(server) {
		return Account{}, fmt.Errorf("%w: %q names no server", ErrAccount, repo)
	}
	asked := command.Command{
		Name: h.program,
		Args: []string{"api", "--hostname", server, "user", "--jq", ".id, .login, (.name // .login)"},
	}
	answer, err := command.Output(ctx, r, asked)
	if err != nil {
		return Account{}, err
	}
	// The answer comes from outside: every part is checked before it is used.
	parts := strings.Split(answer, "\n")
	if len(parts) != 3 || !accountID.MatchString(parts[0]) || !accountLogin.MatchString(parts[1]) {
		return Account{}, ErrAccount
	}
	name := parts[2]
	if !accountName.MatchString(name) {
		name = parts[1]
	}
	return Account{Name: name, Email: parts[0] + "+" + parts[1] + "@users.noreply." + server}, nil
}

// PullRequest is the command that opens a pull request for a branch of the repo of the given address, from its
// clone in the given folder, with a title and with the text of a file as its description. The repo is named to
// the program of the host, which otherwise picks one by itself. The program prints the address of the pull
// request. The title is joined to its switch, so that no title is read as a switch of its own.
func (h Host) PullRequest(dir, repo, branch, title, descriptionFile string) (command.Command, error) {
	named, err := repoName(repo)
	if err != nil {
		return command.Command{}, err
	}
	return command.Command{
		Dir:  dir,
		Name: h.program,
		Args: []string{"pr", "create", "--repo", named, "--head", branch, "--title=" + title, "--body-file", descriptionFile},
	}, nil
}

// repoName is the repo of an address as the program of the host names it: <server>/<owner>/<repo>.
func repoName(repo string) (string, error) {
	address, err := url.Parse(repo)
	if err != nil {
		return "", fmt.Errorf("%w: %q", ErrRepo, repo)
	}
	server := address.Hostname()
	path := strings.TrimSuffix(strings.Trim(address.Path, "/"), ".git")
	if !serverName.MatchString(server) || !ownerAndName.MatchString(path) {
		return "", fmt.Errorf("%w: %q", ErrRepo, repo)
	}
	return server + "/" + path, nil
}
