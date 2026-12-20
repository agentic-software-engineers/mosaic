// Package run keeps the runs of an issue: what a run is, the check of its values, and its files in the store.
package run

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/agentic-software-engineers/mosaic/internal/fault"
	"github.com/agentic-software-engineers/mosaic/internal/issue"
	"github.com/agentic-software-engineers/mosaic/internal/store"
)

// ErrNoRun is the error for a run the issue does not hold.
var ErrNoRun = fault.NotExist("no such run")

// ErrNumber is the error for a run number outside 1 to 999.
var ErrNumber = fault.Invalid("a run number is 1 to 999")

// ErrTime is the error for a run without a start, or with an end before its start.
var ErrTime = fault.Invalid("a run has a start, and its end is not before the start")

// ErrResult is the error for a result that does not fit: unknown, missing at the end or set before it.
var ErrResult = fault.Invalid("a run that ended is done or broken, and a run that is going has no result")

// ErrReason is the error for a reason that is too long or has more than one line.
var ErrReason = fault.Invalid("the reason of a run is one line of at most 500 characters")

const (
	// maxRuns is the highest number a run of an issue can have.
	maxRuns = 999
	// maxReason is the highest count of characters of a reason.
	maxReason = 500
)

// Result is how a run ended.
type Result string

const (
	// ResultDone built the issue and opened its pull request.
	ResultDone Result = "done"
	// ResultBroken broke off, for the reason the run holds.
	ResultBroken Result = "broken"
)

// results lists every way a run can end.
var results = []Result{ResultDone, ResultBroken}

// Run is one attempt to build an issue.
type Run struct {
	Number  int       `json:"number"`
	Started time.Time `json:"started"`
	// Ended and Result are empty while the run is going.
	Ended       time.Time `json:"ended,omitzero"`
	Result      Result    `json:"result,omitempty"`
	Reason      string    `json:"reason,omitempty"`
	Branch      string    `json:"branch,omitempty"`
	PullRequest string    `json:"pull_request,omitempty"`
}

// Check checks every value of a run.
func (r Run) Check() error {
	if r.Number < 1 || r.Number > maxRuns {
		return ErrNumber
	}
	if r.Started.IsZero() || (!r.Ended.IsZero() && r.Ended.Before(r.Started)) {
		return ErrTime
	}
	going := r.Ended.IsZero()
	if going && r.Result != "" {
		return ErrResult
	}
	if !going && !slices.Contains(results, r.Result) {
		return ErrResult
	}
	if strings.ContainsAny(r.Reason, "\r\n") || utf8.RuneCountInString(r.Reason) > maxReason {
		return ErrReason
	}
	if r.Branch != "" {
		if err := issue.CheckBranch(r.Branch); err != nil {
			return err
		}
	}
	if r.PullRequest != "" {
		if err := issue.CheckPullRequest(r.PullRequest); err != nil {
			return err
		}
	}
	return nil
}

// Reason is a text as the reason of a run takes it: its first line, cut to the highest count of characters.
func Reason(text string) string {
	line, _, _ := strings.Cut(strings.ReplaceAll(text, "\r", ""), "\n")
	if characters := []rune(line); len(characters) > maxReason {
		line = string(characters[:maxReason])
	}
	return line
}

// Add starts a new run of an issue under the next number.
func Add(s *store.Store, projectName, issueNumber string) (Run, error) {
	runs, err := List(s, projectName, issueNumber)
	if err != nil {
		return Run{}, err
	}
	next := 1
	if len(runs) > 0 {
		next = runs[len(runs)-1].Number + 1
	}
	run := Run{Number: next, Started: time.Now().UTC().Truncate(time.Second)}
	return run, Save(s, projectName, issueNumber, run)
}

// Save writes a run of an issue, new or changed.
func Save(s *store.Store, projectName, issueNumber string, run Run) error {
	if err := run.Check(); err != nil {
		return err
	}
	folder, err := Dir(s, projectName, issueNumber, run.Number)
	if err != nil {
		return err
	}
	return store.WriteJSON(filepath.Join(folder, "run.json"), run)
}

// Read reads one run of an issue.
func Read(s *store.Store, projectName, issueNumber string, number int) (Run, error) {
	var run Run
	folder, err := Dir(s, projectName, issueNumber, number)
	if err != nil {
		return run, err
	}
	err = store.ReadJSON(filepath.Join(folder, "run.json"), &run)
	if errors.Is(err, fs.ErrNotExist) {
		return run, fmt.Errorf("%w: %d", ErrNoRun, number)
	}
	return run, err
}

// List reads every run of an issue, in the order of their numbers.
func List(s *store.Store, projectName, issueNumber string) ([]Run, error) {
	if _, err := issue.Read(s, projectName, issueNumber); err != nil {
		return nil, err
	}
	folder, err := issue.Dir(s, projectName, issueNumber)
	if err != nil {
		return nil, err
	}
	names, err := store.Folders(filepath.Join(folder, "runs"))
	if err != nil {
		return nil, err
	}
	var runs []Run
	for _, name := range names {
		number, err := strconv.Atoi(name)
		// A folder that is no run is left out, as is 01 beside 1.
		if err != nil || strconv.Itoa(number) != name {
			continue
		}
		run, err := Read(s, projectName, issueNumber, number)
		if errors.Is(err, ErrNoRun) || errors.Is(err, ErrNumber) {
			continue
		}
		if err != nil {
			return nil, err
		}
		runs = append(runs, run)
	}
	slices.SortFunc(runs, func(a, b Run) int { return a.Number - b.Number })
	return runs, nil
}

// Dir is the folder of a run in the store. It checks the name of the project, the number of the issue and the
// number of the run.
func Dir(s *store.Store, projectName, issueNumber string, number int) (string, error) {
	folder, err := issue.Dir(s, projectName, issueNumber)
	if err != nil {
		return "", err
	}
	if number < 1 || number > maxRuns {
		return "", ErrNumber
	}
	return filepath.Join(folder, "runs", strconv.Itoa(number)), nil
}
