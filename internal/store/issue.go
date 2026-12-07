package store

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
)

// ErrNoIssue is the error for an issue the project does not hold.
var ErrNoIssue = errors.New("no such issue")

// ErrNumber is the error for an issue number that is not a number of three to six digits.
var ErrNumber = errors.New("an issue number has three to six digits and nothing else")

// ErrTitle is the error for a title that is empty, too long or has more than one line.
var ErrTitle = errors.New("the title of an issue is one line of 1 to 120 characters")

// ErrDescription is the error for a description that is empty or too long.
var ErrDescription = errors.New("the description of an issue has 1 to 100000 characters")

// ErrState is the error for a state an issue cannot stand in.
var ErrState = errors.New("an issue is entered, released, building, built, stuck, merged or closed")

// ErrBranch is the error for a branch that is not one of Mosaic.
var ErrBranch = errors.New("the branch of an issue is mosaic/<number>-<name> with small letters, digits and hyphens")

// ErrPullRequest is the error for a pull request address that is no https address.
var ErrPullRequest = errors.New("the pull request of an issue is an https address of at most 255 characters")

// ErrInput is the error for a document that is not a file.
var ErrInput = errors.New("a document of an issue is a file")

// ErrInputExists is the error for a second document of the same name.
var ErrInputExists = errors.New("the issue has a document of this name")

// ErrInputTooLarge is the error for a document above the limit of 10 MB.
var ErrInputTooLarge = errors.New("a document of an issue has at most 10 MB")

// ErrInputCount is the error for one document more than an issue may have.
var ErrInputCount = errors.New("an issue has at most 20 documents")

var (
	issueNumber = regexp.MustCompile(`^[0-9]{3,6}$`)
	issueBranch = regexp.MustCompile(`^mosaic/[0-9]{3,6}-[a-z0-9-]+$`)
	// Printable characters without a space: an address as GitHub prints it.
	address = regexp.MustCompile(`^https://[!-~]+$`)
)

const (
	// maxInput is the size limit of one document in bytes. Documents end up in the Git of the project.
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
	// StateEntered is written down and waits for the developer's go.
	StateEntered State = "entered"
	// StateReleased has the developer's go: the next run builds it.
	StateReleased State = "released"
	// StateBuilding is being built by a run.
	StateBuilding State = "building"
	// StateBuilt has an open pull request.
	StateBuilt State = "built"
	// StateStuck has a run that could not go on and left a report.
	StateStuck State = "stuck"
	// StateMerged has a merged pull request.
	StateMerged State = "merged"
	// StateClosed has a pull request that was closed without a merge.
	StateClosed State = "closed"
)

// states lists every state an issue can stand in.
var states = []State{StateEntered, StateReleased, StateBuilding, StateBuilt, StateStuck, StateMerged, StateClosed}

// Issue is one piece of work the developer wants built.
type Issue struct {
	Number      string    `json:"number"`
	Title       string    `json:"title"`
	State       State     `json:"state"`
	Branch      string    `json:"branch,omitempty"`
	PullRequest string    `json:"pull_request,omitempty"`
	Entered     time.Time `json:"entered"`
}

// check checks every value of an issue.
func (i Issue) check() error {
	if !issueNumber.MatchString(i.Number) {
		return ErrNumber
	}
	if !oneLine(i.Title, maxTitle) {
		return ErrTitle
	}
	if !slices.Contains(states, i.State) {
		return ErrState
	}
	if i.Branch != "" && (len(i.Branch) > maxAddress || !issueBranch.MatchString(i.Branch)) {
		return ErrBranch
	}
	if i.PullRequest != "" && (len(i.PullRequest) > maxAddress || !address.MatchString(i.PullRequest)) {
		return ErrPullRequest
	}
	return nil
}

// oneLine reports whether a text is not empty, has no space around it, no line break and at most max characters.
func oneLine(text string, limit int) bool {
	return text != "" && text == strings.TrimSpace(text) && !strings.ContainsAny(text, "\r\n") &&
		utf8.RuneCountInString(text) <= limit
}

// AddIssue writes a new issue of a project down under the next number. It starts as entered.
func (s *Store) AddIssue(project, title, description string) (Issue, error) {
	title = strings.TrimSpace(title)
	if !oneLine(title, maxTitle) {
		return Issue{}, ErrTitle
	}
	if strings.TrimSpace(description) == "" || utf8.RuneCountInString(description) > maxDescription {
		return Issue{}, ErrDescription
	}
	issues, err := s.Issues(project)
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
	issue := Issue{
		Number:  fmt.Sprintf("%03d", next),
		Title:   title,
		State:   StateEntered,
		Entered: time.Now().UTC().Truncate(time.Second),
	}
	if err := checkIssue(project, issue.Number); err != nil {
		return Issue{}, err
	}
	if err := write(filepath.Join(s.issueDir(project, issue.Number), "issue.md"), []byte(description)); err != nil {
		return Issue{}, err
	}
	return issue, s.SaveIssue(project, issue)
}

// SaveIssue writes an issue of a project, new or changed.
func (s *Store) SaveIssue(project string, issue Issue) error {
	if !projectName.MatchString(project) {
		return ErrName
	}
	if err := issue.check(); err != nil {
		return err
	}
	return writeJSON(filepath.Join(s.issueDir(project, issue.Number), "issue.json"), issue)
}

// Issue reads one issue of a project.
func (s *Store) Issue(project, number string) (Issue, error) {
	var issue Issue
	if err := checkIssue(project, number); err != nil {
		return issue, err
	}
	err := readJSON(filepath.Join(s.issueDir(project, number), "issue.json"), &issue)
	if errors.Is(err, fs.ErrNotExist) {
		return issue, fmt.Errorf("%w: %s", ErrNoIssue, number)
	}
	return issue, err
}

// Description reads what the developer wrote about an issue.
func (s *Store) Description(project, number string) (string, error) {
	if err := checkIssue(project, number); err != nil {
		return "", err
	}
	text, err := os.ReadFile(filepath.Join(s.issueDir(project, number), "issue.md"))
	if errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("%w: %s", ErrNoIssue, number)
	}
	return string(text), err
}

// AddInput copies a document to an issue, under the name the file has.
func (s *Store) AddInput(project, number, file string) error {
	if _, err := s.Issue(project, number); err != nil {
		return err
	}
	info, err := os.Stat(file)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%w: %s", ErrInput, file)
	}
	if info.Size() > maxInput {
		return fmt.Errorf("%w: %s", ErrInputTooLarge, file)
	}
	dir, err := s.InputDir(project, number)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	documents, err := os.ReadDir(dir)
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
	target, err := os.OpenFile(filepath.Join(dir, filepath.Base(file)), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("%w: %s", ErrInputExists, filepath.Base(file))
	}
	if err != nil {
		return err
	}
	_, err = io.Copy(target, source)
	return errors.Join(err, target.Close())
}

// InputDir is the folder of the documents of an issue. It exists only when the issue has some.
func (s *Store) InputDir(project, number string) (string, error) {
	if err := checkIssue(project, number); err != nil {
		return "", err
	}
	return filepath.Join(s.issueDir(project, number), "input"), nil
}

// Issues reads every issue of a project, in the order of their numbers.
func (s *Store) Issues(project string) ([]Issue, error) {
	if _, err := s.Project(project); err != nil {
		return nil, err
	}
	numbers, err := folders(filepath.Join(s.projectDir(project), "issues"))
	if err != nil {
		return nil, err
	}
	var issues []Issue
	for _, number := range numbers {
		issue, err := s.Issue(project, number)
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

// checkIssue checks the name of a project and the number of an issue.
func checkIssue(project, number string) error {
	if !projectName.MatchString(project) {
		return ErrName
	}
	if !issueNumber.MatchString(number) {
		return ErrNumber
	}
	return nil
}

func (s *Store) issueDir(project, number string) string {
	return filepath.Join(s.projectDir(project), "issues", number)
}
