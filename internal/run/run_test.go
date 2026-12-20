package run_test

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/agentic-software-engineers/mosaic/internal/fault"
	"github.com/agentic-software-engineers/mosaic/internal/issue"
	"github.com/agentic-software-engineers/mosaic/internal/project"
	"github.com/agentic-software-engineers/mosaic/internal/run"
	"github.com/agentic-software-engineers/mosaic/internal/store"
)

// started is the start of the runs the tests save.
var started = time.Date(2026, 12, 7, 18, 0, 0, 0, time.UTC)

// notes is a store that holds the project shop with the issue 001.
func notes(t *testing.T) (*store.Store, string) {
	t.Helper()
	root := t.TempDir()
	s := store.Open(root)
	if err := project.Save(s, project.Project{Name: "shop", Repo: "https://example.com/team/shop.git", Host: "github", Stack: "plain", Agent: "claude"}); err != nil {
		t.Fatalf("project.Save = %v", err)
	}
	if _, err := issue.Add(s, "shop", "Notes", "A page for notes.", "feat/notes"); err != nil {
		t.Fatalf("issue.Add = %v", err)
	}
	return s, root
}

// save writes the runs of the issue 001 with the given numbers.
func save(t *testing.T, s *store.Store, numbers ...int) {
	t.Helper()
	for _, number := range numbers {
		if err := run.Save(s, "shop", "001", run.Run{Number: number, Started: started}); err != nil {
			t.Fatalf("Save = %v", err)
		}
	}
}

func TestSaveWritesItsFile(t *testing.T) {
	root := t.TempDir()
	s := store.Open(root)

	if err := run.Save(s, "shop", "001", run.Run{Number: 1, Started: started}); err != nil {
		t.Fatalf("Save = %v", err)
	}

	want := `{
    "number": 1,
    "started": "2026-12-07T18:00:00Z"
}
`
	got, err := os.ReadFile(filepath.Join(root, "projects", "shop", "issues", "001", "runs", "1", "run.json"))
	if err != nil || string(got) != want {
		t.Errorf("run.json reads %q, %v, want %q", got, err, want)
	}
}

func TestReasonIsTheFirstLineCutToTheLengthARunTakes(t *testing.T) {
	cases := map[string]string{
		"Clone the repo: git ended with exit code 128": "Clone the repo: git ended with exit code 128",
		"the first line\nthe second line":              "the first line",
		"a line from Windows\r\nand more":              "a line from Windows",
		strings.Repeat("ä", 600):                       strings.Repeat("ä", 500),
		"":                                             "",
	}
	for text, want := range cases {
		got := run.Reason(text)

		if got != want {
			t.Errorf("Reason(%q) = %q, want %q", text, got, want)
		}
		// What Reason hands back is what a run takes as its reason.
		ended := run.Run{Number: 1, Started: started, Ended: started, Result: run.ResultBroken, Reason: got}
		if err := ended.Check(); err != nil {
			t.Errorf("a run with the reason %q gives %v, want it accepted", got, err)
		}
	}
}

func TestRunIsReadBackAsSaved(t *testing.T) {
	s := store.Open(t.TempDir())
	want := run.Run{
		Number:      2,
		Started:     started,
		Ended:       started.Add(30 * time.Minute),
		Result:      run.ResultDone,
		Reason:      "all checks are green",
		Branch:      "feat/notes",
		PullRequest: "https://example.com/team/shop/pull/1",
	}
	if err := run.Save(s, "shop", "001", want); err != nil {
		t.Fatalf("Save = %v", err)
	}

	got, err := run.Read(s, "shop", "001", 2)

	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Read = %+v, %v, want %+v", got, err, want)
	}
}

func TestSaveWritesAChangedRunOverTheOldOne(t *testing.T) {
	s := store.Open(t.TempDir())
	entry := run.Run{Number: 1, Started: started}
	if err := run.Save(s, "shop", "001", entry); err != nil {
		t.Fatalf("Save = %v", err)
	}
	entry.Ended = started.Add(time.Minute)
	entry.Result = run.ResultBroken
	entry.Reason = "Docker did not answer"

	if err := run.Save(s, "shop", "001", entry); err != nil {
		t.Fatalf("Save = %v", err)
	}

	got, err := run.Read(s, "shop", "001", 1)
	if err != nil || !reflect.DeepEqual(got, entry) {
		t.Errorf("Read = %+v, %v, want %+v", got, err, entry)
	}
}

func TestRunThatIsMissingIsNamedSo(t *testing.T) {
	s := store.Open(t.TempDir())

	_, err := run.Read(s, "shop", "001", 4)

	if !errors.Is(err, run.ErrNoRun) || err.Error() != "no such run: 4" {
		t.Errorf("Read = %v, want %q", err, "no such run: 4")
	}
}

func TestDirIsTheFolderOfTheRun(t *testing.T) {
	root := t.TempDir()

	got, err := run.Dir(store.Open(root), "shop", "001", 12)

	want := filepath.Join(root, "projects", "shop", "issues", "001", "runs", "12")
	if err != nil || got != want {
		t.Errorf("Dir = %q, %v, want %q", got, err, want)
	}
}

func TestRunRefusesNamesAndNumbersThatCannotNameAFolder(t *testing.T) {
	s := store.Open(t.TempDir())

	_, name := run.Read(s, "../shop", "001", 1)
	_, number := run.Read(s, "shop", "../001", 1)
	_, low := run.Dir(s, "shop", "001", 0)
	_, high := run.Dir(s, "shop", "001", 1000)

	if !errors.Is(name, project.ErrName) || !errors.Is(number, issue.ErrNumber) {
		t.Errorf("Read = %v and %v, want %v and %v", name, number, project.ErrName, issue.ErrNumber)
	}
	if !errors.Is(low, run.ErrNumber) || !errors.Is(high, run.ErrNumber) {
		t.Errorf("Dir = %v for 0 and %v for 1000, want %v for both", low, high, run.ErrNumber)
	}
}

func TestSaveChecksEveryValue(t *testing.T) {
	cases := []struct {
		name   string
		change func(*run.Run)
		want   error
	}{
		{"the number 0", func(r *run.Run) { r.Number = 0 }, run.ErrNumber},
		{"the number 1000", func(r *run.Run) { r.Number = 1000 }, run.ErrNumber},
		{"no start", func(r *run.Run) { r.Started = time.Time{} }, run.ErrTime},
		{"an end before the start", func(r *run.Run) { r.Ended = started.Add(-time.Second) }, run.ErrTime},
		{"an end without a result", func(r *run.Run) { r.Result = "" }, run.ErrResult},
		{"a result without an end", func(r *run.Run) { r.Ended = time.Time{} }, run.ErrResult},
		{"a result that is none", func(r *run.Run) { r.Result = "fertig" }, run.ErrResult},
		{"a result Mosaic no longer has", func(r *run.Run) { r.Result = "stuck" }, run.ErrResult},
		{"a reason of two lines", func(r *run.Run) { r.Reason = "no Docker\nand more" }, run.ErrReason},
		{"a reason of 501 characters", func(r *run.Run) { r.Reason = strings.Repeat("ä", 501) }, run.ErrReason},
		{"a branch that is not one of Mosaic", func(r *run.Run) { r.Branch = "main" }, issue.ErrBranch},
		{"a branch that starts with a hyphen", func(r *run.Run) { r.Branch = "--force" }, issue.ErrBranch},
		{"a pull request without https", func(r *run.Run) { r.PullRequest = "http://example.com/pull/1" }, issue.ErrPullRequest},
		{"a pull request that starts with a hyphen", func(r *run.Run) { r.PullRequest = "--repo=x" }, issue.ErrPullRequest},
	}
	for _, c := range cases {
		root := t.TempDir()
		entry := run.Run{Number: 1, Started: started, Ended: started.Add(time.Hour), Result: run.ResultDone}
		c.change(&entry)

		err := run.Save(store.Open(root), "shop", "001", entry)

		if entries, _ := os.ReadDir(root); !errors.Is(err, c.want) || len(entries) != 0 {
			t.Errorf("%s: Save = %v with %d entries in the store, want %v and nothing written", c.name, err, len(entries), c.want)
		}
	}
}

func TestSaveTakesTheOutermostValuesThatAreAllowed(t *testing.T) {
	entry := run.Run{
		Number:  999,
		Started: started,
		Ended:   started,
		Result:  run.ResultBroken,
		Reason:  strings.Repeat("ä", 500),
	}

	if err := run.Save(store.Open(t.TempDir()), "shop", "001", entry); err != nil {
		t.Errorf("Save = %v, want the run accepted", err)
	}
}

func TestAddGivesRisingNumbersAndStartsNow(t *testing.T) {
	s, _ := notes(t)
	before := time.Now().UTC().Truncate(time.Second)

	first, err1 := run.Add(s, "shop", "001")
	second, err2 := run.Add(s, "shop", "001")

	if err1 != nil || err2 != nil {
		t.Fatalf("Add = %v, %v", err1, err2)
	}
	if first.Number != 1 || second.Number != 2 {
		t.Errorf("Add = the runs %d and %d, want 1 and 2", first.Number, second.Number)
	}
	if first.Started.Before(before) || !first.Ended.IsZero() || first.Result != "" {
		t.Errorf("Add = %+v, want a run that started now and is going", first)
	}
	stored, err := run.Read(s, "shop", "001", 2)
	if err != nil || !reflect.DeepEqual(stored, second) {
		t.Errorf("Read = %+v, %v, want %+v", stored, err, second)
	}
}

func TestAddCountsOnFromTheHighestNumber(t *testing.T) {
	s, _ := notes(t)
	save(t, s, 2, 9)

	added, err := run.Add(s, "shop", "001")

	if err != nil || added.Number != 10 {
		t.Errorf("Add = the run %d, %v, want 10", added.Number, err)
	}
}

func TestAddRefusesTheThousandthRun(t *testing.T) {
	s, _ := notes(t)
	save(t, s, 999)

	_, err := run.Add(s, "shop", "001")

	if !errors.Is(err, run.ErrNumber) {
		t.Errorf("Add = %v, want %v", err, run.ErrNumber)
	}
}

func TestAddNeedsAnIssueTheProjectHolds(t *testing.T) {
	s, root := notes(t)

	_, err := run.Add(s, "shop", "007")

	_, stat := os.Stat(filepath.Join(root, "projects", "shop", "issues", "007"))
	if !errors.Is(err, issue.ErrNoIssue) || !os.IsNotExist(stat) {
		t.Errorf("Add = %v and the folder of the issue gives %v, want %v and no folder", err, stat, issue.ErrNoIssue)
	}
}

func TestRunsAreListedByNumber(t *testing.T) {
	s, root := notes(t)
	save(t, s, 10, 2, 1)
	runs := filepath.Join(root, "projects", "shop", "issues", "001", "runs")
	// None of these is a run: no number, another spelling of 1, no run.json.
	for _, name := range []string{"notes", "01", "3"} {
		if err := os.MkdirAll(filepath.Join(runs, name), 0o750); err != nil {
			t.Fatal(err)
		}
	}

	listed, err := run.List(s, "shop", "001")

	var got []int
	for _, entry := range listed {
		got = append(got, entry.Number)
	}
	if want := []int{1, 2, 10}; err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("List = the runs %v, %v, want %v", got, err, want)
	}
}

func TestRunsOfAnIssueWithoutRunsAreNone(t *testing.T) {
	s, _ := notes(t)

	listed, err := run.List(s, "shop", "001")

	if err != nil || len(listed) != 0 {
		t.Errorf("List = %v, %v, want no runs", listed, err)
	}
}

func TestRunsNeedAnIssueTheProjectHolds(t *testing.T) {
	s, _ := notes(t)

	_, err := run.List(s, "shop", "007")

	if !errors.Is(err, issue.ErrNoIssue) {
		t.Errorf("List = %v, want %v", err, issue.ErrNoIssue)
	}
}

func TestEveryErrorOfARunHasItsKind(t *testing.T) {
	kinds := map[error]error{
		run.ErrNoRun:  fault.ErrNotExist,
		run.ErrNumber: fault.ErrInvalid,
		run.ErrTime:   fault.ErrInvalid,
		run.ErrResult: fault.ErrInvalid,
		run.ErrReason: fault.ErrInvalid,
	}
	for err, kind := range kinds {
		if !errors.Is(err, kind) {
			t.Errorf("%q is not of the kind %q", err, kind)
		}
	}
	if _, err := run.Read(store.Open(t.TempDir()), "shop", "001", 4); !errors.Is(err, fault.ErrNotExist) {
		t.Errorf("Read of a missing run = %v, want an error of the kind %q", err, fault.ErrNotExist)
	}
}
