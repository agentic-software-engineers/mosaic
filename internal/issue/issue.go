// Package issue keeps the issues of a project: what an issue is, the check of its values, and its files in the
// store.
package issue

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/agentic-software-engineers/mosaic/internal/fault"
	"github.com/agentic-software-engineers/mosaic/internal/project"
	"github.com/agentic-software-engineers/mosaic/internal/store"
)

// ErrNoIssue is the error for an issue the project does not hold.
var ErrNoIssue = fault.NotExist("no such issue")

// ErrNumber is the error for an issue number that is not a number of three to six digits.
var ErrNumber = fault.Invalid("an issue number has three to six digits and nothing else")

// ErrTitle is the error for a title that is empty, too long or has more than one line.
var ErrTitle = fault.Invalid("the title of an issue is one line of 1 to 120 characters")

// ErrDescription is the error for a description that is empty or too long.
var ErrDescription = fault.Invalid("the description of an issue has 1 to 100000 characters")

// ErrState is the error for a state an issue cannot stand in.
var ErrState = fault.Invalid("an issue is entered, released, building, built or broken")

// ErrBranch is the error for a branch that is missing or has another form than <type>/<name>.
var ErrBranch = fault.Invalid("the branch of an issue is <type>/<name>: the type one of Conventional Commits, the name of small letters, digits and hyphens")

// ErrPullRequest is the error for a pull request address that is no https address.
var ErrPullRequest = fault.Invalid("the pull request of an issue is an https address of at most 255 characters")

// ErrNoInput is the error for a document that does not exist.
var ErrNoInput = fault.NotExist("no such document")

// ErrInput is the error for a document that is not a file.
var ErrInput = fault.Invalid("a document of an issue is a file")

// ErrInputExists is the error for a second document of the same name.
var ErrInputExists = fault.Exists("the issue has a document of this name")

// ErrInputTooLarge is the error for a document above the limit of 10 MB.
var ErrInputTooLarge = fault.TooLarge("a document of an issue has at most 10 MB")

// ErrInputCount is the error for one document more than an issue may have.
var ErrInputCount = fault.Invalid("an issue has at most 20 documents")

var (
	issueNumber = regexp.MustCompile(`^[0-9]{3,6}$`)
	// The types are the ones of Conventional Commits.
	issueBranch = regexp.MustCompile(
		`^(build|chore|ci|docs|feat|fix|perf|refactor|revert|style|test)/[a-z0-9]+(-[a-z0-9]+)*$`)
	// Printable characters without a space: an address as GitHub prints it.
	address = regexp.MustCompile(`^https://[!-~]+$`)
)

const (
	// maxInput is the size limit of one document in bytes. Documents are handed to the container of the agent.
	maxInput = 10 << 20
	// maxInputs is the highest count of documents of one issue.
	maxInputs = 20
	// maxTitle and maxDescription are the highest counts of characters.
	maxTitle       = 120
	maxDescription = 100000
	// maxAddress is the highest count of characters of a branch and of a pull request address.
	maxAddress = 255
)

// State is where an issue stands.
type State string

const (
	// StateEntered is written down.
	StateEntered State = "entered"
	// StateReleased has the developer's go for a run. No command sets it yet: a run builds an issue in any state.
	StateReleased State = "released"
	// StateBuilding is being built by a run.
	StateBuilding State = "building"
	// StateBuilt has an open pull request.
	StateBuilt State = "built"
	// StateBroken has a last run that broke off. The run holds the reason.
	StateBroken State = "broken"
)

// states lists every state an issue can stand in.
var states = []State{StateEntered, StateReleased, StateBuilding, StateBuilt, StateBroken}

// Issue is one piece of work the developer wants built.
type Issue struct {
	Number string `json:"number"`
	Title  string `json:"title"`
	State  State  `json:"state"`
	// Branch is the branch the issue is built on. A run makes it, or goes on with it when the repo has it.
	Branch      string    `json:"branch"`
	PullRequest string    `json:"pull_request,omitempty"`
	Entered     time.Time `json:"entered"`
}

// Text is an issue as one text: its title as the heading, and below it the given description.
func (i Issue) Text(description string) string {
	return "# " + i.Title + "\n\n" + strings.TrimSpace(description) + "\n"
}

// Check checks every value of an issue.
func (i Issue) Check() error {
	if !issueNumber.MatchString(i.Number) {
		return ErrNumber
	}
	if !oneLine(i.Title, maxTitle) {
		return ErrTitle
	}
	if !slices.Contains(states, i.State) {
		return ErrState
	}
	if err := CheckBranch(i.Branch); err != nil {
		return err
	}
	if i.PullRequest != "" {
		if err := CheckPullRequest(i.PullRequest); err != nil {
			return err
		}
	}
	return nil
}

// CheckBranch checks that a branch has the form <type>/<name>, such as feat/notes.
func CheckBranch(branch string) error {
	if len(branch) > maxAddress || !issueBranch.MatchString(branch) {
		return ErrBranch
	}
	return nil
}

// CheckPullRequest checks that the address of a pull request is an https address.
func CheckPullRequest(pullRequest string) error {
	if len(pullRequest) > maxAddress || !address.MatchString(pullRequest) {
		return ErrPullRequest
	}
	return nil
}

// oneLine reports whether a text is not empty, has no space around it, no line break and at most max characters.
func oneLine(text string, limit int) bool {
	return text != "" && text == strings.TrimSpace(text) && !strings.ContainsAny(text, "\r\n") &&
		utf8.RuneCountInString(text) <= limit
}

// Add writes a new issue of a project down under the next number, with the branch it is built on. It starts as
// entered.
func Add(s *store.Store, projectName, title, description, branch string) (Issue, error) {
	title = strings.TrimSpace(title)
	if !oneLine(title, maxTitle) {
		return Issue{}, ErrTitle
	}
	if err := CheckBranch(branch); err != nil {
		return Issue{}, err
	}
	if strings.TrimSpace(description) == "" || utf8.RuneCountInString(description) > maxDescription {
		return Issue{}, ErrDescription
	}
	issues, err := List(s, projectName)
	if err != nil {
		return Issue{}, err
	}
	next := 1
	if len(issues) > 0 {
		last, err := strconv.Atoi(issues[len(issues)-1].Number)
		if err != nil {
			return Issue{}, err
		}
		next = last + 1
	}
	number, folder, err := claim(s, projectName, next)
	if err != nil {
		return Issue{}, err
	}
	issue := Issue{
		Number:  number,
		Title:   title,
		State:   StateEntered,
		Branch:  branch,
		Entered: time.Now().UTC().Truncate(time.Second),
	}
	// An issue that cannot be written gives its number back.
	if err := store.Write(filepath.Join(folder, "issue.md"), []byte(description)); err != nil {
		return Issue{}, errors.Join(err, os.RemoveAll(folder))
	}
	if err := Save(s, projectName, issue); err != nil {
		return Issue{}, errors.Join(err, os.RemoveAll(folder))
	}
	return issue, nil
}

// claim makes the folder of a new issue and hands back its number: the first number from the given one on that
// has no folder. Making the folder is what takes the number: of two calls at the same time only one makes it, and
// the other goes on to the next number.
func claim(s *store.Store, projectName string, from int) (number, folder string, err error) {
	for next := from; ; next++ {
		number = fmt.Sprintf("%03d", next)
		// A number that has grown too long ends the search.
		if folder, err = Dir(s, projectName, number); err != nil {
			return "", "", err
		}
		if err = os.MkdirAll(filepath.Dir(folder), 0o750); err != nil {
			return "", "", err
		}
		if err = os.Mkdir(folder, 0o750); !errors.Is(err, fs.ErrExist) {
			return number, folder, err
		}
	}
}

// Save writes an issue of a project, new or changed.
func Save(s *store.Store, projectName string, issue Issue) error {
	if err := issue.Check(); err != nil {
		return err
	}
	folder, err := Dir(s, projectName, issue.Number)
	if err != nil {
		return err
	}
	return store.WriteJSON(filepath.Join(folder, "issue.json"), issue)
}

// Read reads one issue of a project.
func Read(s *store.Store, projectName, number string) (Issue, error) {
	var issue Issue
	folder, err := Dir(s, projectName, number)
	if err != nil {
		return issue, err
	}
	err = store.ReadJSON(filepath.Join(folder, "issue.json"), &issue)
	if errors.Is(err, fs.ErrNotExist) {
		return issue, fmt.Errorf("%w: %s", ErrNoIssue, number)
	}
	return issue, err
}

// Description reads what the developer wrote about an issue.
func Description(s *store.Store, projectName, number string) (string, error) {
	file, err := DescriptionFile(s, projectName, number)
	if err != nil {
		return "", err
	}
	text, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("%w: %s", ErrNoIssue, number)
	}
	return string(text), err
}

// Remove deletes an issue of a project: its description, its documents and what is written down about its runs.
func Remove(s *store.Store, projectName, number string) error {
	if _, err := Read(s, projectName, number); err != nil {
		return err
	}
	folder, err := Dir(s, projectName, number)
	if err != nil {
		return err
	}
	return os.RemoveAll(folder)
}

// DescriptionFile is the file that holds what the developer wrote about an issue.
func DescriptionFile(s *store.Store, projectName, number string) (string, error) {
	folder, err := Dir(s, projectName, number)
	if err != nil {
		return "", err
	}
	return filepath.Join(folder, "issue.md"), nil
}

// AddInput copies a document to an issue, under the name the file has.
func AddInput(s *store.Store, projectName, number, file string) error {
	if _, err := Read(s, projectName, number); err != nil {
		return err
	}
	if err := checkInput(file); err != nil {
		return err
	}
	folder, err := InputDir(s, projectName, number)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(folder, 0o750); err != nil {
		return err
	}
	documents, err := os.ReadDir(folder)
	if err != nil {
		return err
	}
	if len(documents) >= maxInputs {
		return ErrInputCount
	}
	source, err := os.Open(file)
	if err != nil {
		return err
	}
	defer source.Close()
	// O_EXCL: fails when a document of this name is there already.
	target, err := os.OpenFile(filepath.Join(folder, filepath.Base(file)), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("%w: %s", ErrInputExists, filepath.Base(file))
	}
	if err != nil {
		return err
	}
	_, err = io.Copy(target, source)
	return errors.Join(err, target.Close())
}

// CheckInputs checks the documents for one issue before any of them is copied: each is a file of at most 10 MB,
// there are at most 20, and no two have the same name.
func CheckInputs(files []string) error {
	if len(files) > maxInputs {
		return ErrInputCount
	}
	names := make(map[string]bool, len(files))
	for _, file := range files {
		if err := checkInput(file); err != nil {
			return err
		}
		name := filepath.Base(file)
		if names[name] {
			return fmt.Errorf("%w: %s", ErrInputExists, name)
		}
		names[name] = true
	}
	return nil
}

// checkInput checks that a document is a file of at most 10 MB.
func checkInput(file string) error {
	info, err := os.Stat(file)
	if errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%w: %s", ErrNoInput, file)
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%w: %s", ErrInput, file)
	}
	if info.Size() > maxInput {
		return fmt.Errorf("%w: %s", ErrInputTooLarge, file)
	}
	return nil
}

// Inputs lists the names of the documents of an issue, in the order of their names.
func Inputs(s *store.Store, projectName, number string) ([]string, error) {
	if _, err := Read(s, projectName, number); err != nil {
		return nil, err
	}
	folder, err := InputDir(s, projectName, number)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(folder)
	// An issue without documents has no folder for them.
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names, nil
}

// InputDir is the folder of the documents of an issue. It exists only when the issue has some.
func InputDir(s *store.Store, projectName, number string) (string, error) {
	folder, err := Dir(s, projectName, number)
	if err != nil {
		return "", err
	}
	return filepath.Join(folder, "input"), nil
}

// List reads every issue of a project, in the order of their numbers.
func List(s *store.Store, projectName string) ([]Issue, error) {
	if _, err := project.Read(s, projectName); err != nil {
		return nil, err
	}
	folder, err := project.Dir(s, projectName)
	if err != nil {
		return nil, err
	}
	numbers, err := store.Folders(filepath.Join(folder, "issues"))
	if err != nil {
		return nil, err
	}
	var issues []Issue
	for _, number := range numbers {
		issue, err := Read(s, projectName, number)
		// A folder that is no issue is left out.
		if errors.Is(err, ErrNoIssue) || errors.Is(err, ErrNumber) {
			continue
		}
		if err != nil {
			return nil, err
		}
		issues = append(issues, issue)
	}
	// By value, not as text: 1000 comes after 999.
	slices.SortFunc(issues, func(a, b Issue) int {
		if len(a.Number) != len(b.Number) {
			return len(a.Number) - len(b.Number)
		}
		return strings.Compare(a.Number, b.Number)
	})
	return issues, nil
}

// Dir is the folder of an issue in the store. It checks the name of the project and the number of the issue.
func Dir(s *store.Store, projectName, number string) (string, error) {
	folder, err := project.Dir(s, projectName)
	if err != nil {
		return "", err
	}
	if !issueNumber.MatchString(number) {
		return "", ErrNumber
	}
	return filepath.Join(folder, "issues", number), nil
}
