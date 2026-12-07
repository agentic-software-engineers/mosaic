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
)

// ErrNoIssue is the error for an issue the project does not hold.
var ErrNoIssue = errors.New("no such issue")

// ErrNumber is the error for an issue number that is not a number of at least three digits.
var ErrNumber = errors.New("an issue number has at least three digits and nothing else")

var issueNumber = regexp.MustCompile(`^[0-9]{3,}$`)

// ErrTitle is the error for a title that is empty or has more than one line.
var ErrTitle = errors.New("the title of an issue is one line and not empty")

// ErrDescription is the error for an issue that does not say what to build.
var ErrDescription = errors.New("the description of an issue is not empty")

// ErrInput is the error for a document that is not a file.
var ErrInput = errors.New("a document of an issue is a file")

// ErrInputExists is the error for a second document of the same name.
var ErrInputExists = errors.New("the issue has a document of this name")

// ErrInputTooLarge is the error for a document above the limit of 10 MB.
var ErrInputTooLarge = errors.New("a document of an issue has at most 10 MB")

// maxInput is the size limit of one document in bytes. Documents end up in the Git of the project.
const maxInput = 10 << 20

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

// Issue is one piece of work the developer wants built.
type Issue struct {
	Number      string    `json:"number"`
	Title       string    `json:"title"`
	State       State     `json:"state"`
	Branch      string    `json:"branch,omitempty"`
	PullRequest string    `json:"pull_request,omitempty"`
	Entered     time.Time `json:"entered"`
}

// AddIssue writes a new issue of a project down under the next number. It starts as entered.
func (s *Store) AddIssue(project, title, description string) (Issue, error) {
	title = strings.TrimSpace(title)
	if title == "" || strings.ContainsAny(title, "\r\n") {
		return Issue{}, ErrTitle
	}
	if strings.TrimSpace(description) == "" {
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
	if err := write(filepath.Join(s.issueDir(project, issue.Number), "issue.md"), []byte(description)); err != nil {
		return Issue{}, err
	}
	return issue, s.SaveIssue(project, issue)
}

// SaveIssue writes an issue of a project, new or changed.
func (s *Store) SaveIssue(project string, issue Issue) error {
	if err := checkIssue(project, issue.Number); err != nil {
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
