package store_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/agentic-software-engineers/mosaic/internal/store"
)

func TestSaveIssueWritesItsFile(t *testing.T) {
	root := t.TempDir()
	s := store.Open(root)
	issue := store.Issue{
		Number:  "001",
		Title:   "Notes",
		State:   store.StateEntered,
		Entered: time.Date(2026, 12, 7, 18, 0, 0, 0, time.UTC),
	}

	if err := s.SaveIssue("shop", issue); err != nil {
		t.Fatalf("SaveIssue = %v", err)
	}

	want := `{
    "number": "001",
    "title": "Notes",
    "state": "entered",
    "entered": "2026-12-07T18:00:00Z"
}
`
	got, err := os.ReadFile(filepath.Join(root, "projects", "shop", "issues", "001", "issue.json"))
	if err != nil || string(got) != want {
		t.Errorf("issue.json reads %q, %v, want %q", got, err, want)
	}
}

func TestSaveIssueRefusesANumberThatIsNoNumber(t *testing.T) {
	root := t.TempDir()
	s := store.Open(root)
	for _, number := range []string{"", "1", "01", "1a2", "../001", "001/x"} {
		err := s.SaveIssue("shop", store.Issue{Number: number, Title: "Notes", State: store.StateEntered})

		if !errors.Is(err, store.ErrNumber) {
			t.Errorf("number %q: SaveIssue = %v, want %v", number, err, store.ErrNumber)
		}
	}
	if entries, _ := os.ReadDir(root); len(entries) != 0 {
		t.Errorf("the store holds %d entries, want nothing written", len(entries))
	}
}

func TestIssueIsReadBackAsSaved(t *testing.T) {
	s := store.Open(t.TempDir())
	want := store.Issue{
		Number:      "001",
		Title:       "Notes",
		State:       store.StateBuilt,
		Branch:      "mosaic/001-notes",
		PullRequest: "https://example.com/team/shop/pull/1",
		Entered:     time.Date(2026, 12, 7, 18, 0, 0, 0, time.UTC),
	}
	if err := s.SaveIssue("shop", want); err != nil {
		t.Fatalf("SaveIssue = %v", err)
	}

	got, err := s.Issue("shop", "001")

	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Issue = %+v, %v, want %+v", got, err, want)
	}
}

func TestIssueThatIsMissingIsNamedSo(t *testing.T) {
	s := store.Open(t.TempDir())

	_, err := s.Issue("shop", "007")

	if !errors.Is(err, store.ErrNoIssue) || err.Error() != "no such issue: 007" {
		t.Errorf("Issue = %v, want %q", err, "no such issue: 007")
	}
}

func TestSaveIssueRefusesAProjectNameThatCannotNameAFolder(t *testing.T) {
	root := t.TempDir()
	s := store.Open(root)

	err := s.SaveIssue("../shop", store.Issue{Number: "001", Title: "Notes", State: store.StateEntered})

	if entries, _ := os.ReadDir(root); !errors.Is(err, store.ErrName) || len(entries) != 0 {
		t.Errorf("SaveIssue = %v with %d entries in the store, want %v and nothing written", err, len(entries), store.ErrName)
	}
}

func TestIssueRefusesNamesAndNumbersThatCannotNameAFolder(t *testing.T) {
	s := store.Open(t.TempDir())

	_, name := s.Issue("../shop", "001")
	_, number := s.Issue("shop", "../001")

	if !errors.Is(name, store.ErrName) || !errors.Is(number, store.ErrNumber) {
		t.Errorf("Issue = %v and %v, want %v and %v", name, number, store.ErrName, store.ErrNumber)
	}
}

// shop is a store that holds the project shop.
func shop(t *testing.T) (*store.Store, string) {
	t.Helper()
	root := t.TempDir()
	s := store.Open(root)
	if err := s.SaveProject(store.Project{Name: "shop", Repo: "git@example.com:team/shop.git", Stack: "laravel-php"}); err != nil {
		t.Fatalf("SaveProject = %v", err)
	}
	return s, root
}

func TestIssuesAreListedByNumber(t *testing.T) {
	s, root := shop(t)
	for _, number := range []string{"1000", "002", "999", "001"} {
		if err := s.SaveIssue("shop", store.Issue{Number: number, Title: "Issue " + number, State: store.StateEntered}); err != nil {
			t.Fatalf("SaveIssue = %v", err)
		}
	}
	if err := os.MkdirAll(filepath.Join(root, "projects", "shop", "issues", "notes"), 0o750); err != nil {
		t.Fatal(err)
	}

	issues, err := s.Issues("shop")

	var got []string
	for _, issue := range issues {
		got = append(got, issue.Number)
	}
	if want := []string{"001", "002", "999", "1000"}; err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Issues = %v, %v, want %v", got, err, want)
	}
}

func TestIssuesOfAProjectWithoutIssuesAreNone(t *testing.T) {
	s, _ := shop(t)

	issues, err := s.Issues("shop")

	if err != nil || len(issues) != 0 {
		t.Errorf("Issues = %v, %v, want none and no error", issues, err)
	}
}

func TestIssuesNeedAProjectTheStoreHolds(t *testing.T) {
	s, _ := shop(t)

	_, missing := s.Issues("blog")
	_, name := s.Issues("../shop")

	if !errors.Is(missing, store.ErrNoProject) || !errors.Is(name, store.ErrName) {
		t.Errorf("Issues = %v and %v, want %v and %v", missing, name, store.ErrNoProject, store.ErrName)
	}
}

func TestAddIssueGivesRisingNumbersAndStartsAsEntered(t *testing.T) {
	s, _ := shop(t)

	first, err1 := s.AddIssue("shop", "  Notes  ", "A page for notes.")
	second, err2 := s.AddIssue("shop", "Edit notes", "Notes can be changed.")

	if err1 != nil || err2 != nil {
		t.Fatalf("AddIssue = %v, %v", err1, err2)
	}
	want := []store.Issue{
		{Number: "001", Title: "Notes", State: store.StateEntered, Entered: first.Entered},
		{Number: "002", Title: "Edit notes", State: store.StateEntered, Entered: second.Entered},
	}
	got, err := s.Issues("shop")
	if err != nil || !reflect.DeepEqual(got, want) || first.Entered.IsZero() {
		t.Errorf("Issues = %+v, %v, want %+v with a time of entering", got, err, want)
	}
}

func TestAddIssueCountsOnFromTheHighestNumber(t *testing.T) {
	s, _ := shop(t)
	if err := s.SaveIssue("shop", store.Issue{Number: "041", Title: "Earlier", State: store.StateMerged}); err != nil {
		t.Fatalf("SaveIssue = %v", err)
	}

	issue, err := s.AddIssue("shop", "Notes", "A page for notes.")

	if err != nil || issue.Number != "042" {
		t.Errorf("AddIssue = number %q, %v, want 042", issue.Number, err)
	}
}

func TestAddIssueKeepsTheDescriptionAsWritten(t *testing.T) {
	s, root := shop(t)
	description := "A page for notes.\n\n- with a title\n"

	issue, err := s.AddIssue("shop", "Notes", description)

	got, readErr := os.ReadFile(filepath.Join(root, "projects", "shop", "issues", issue.Number, "issue.md"))
	if err != nil || readErr != nil || string(got) != description {
		t.Errorf("AddIssue = %v, issue.md reads %q, %v, want %q", err, got, readErr, description)
	}
}

func TestAddIssueRefusesWhatSaysNothing(t *testing.T) {
	s, root := shop(t)

	_, empty := s.AddIssue("shop", "  ", "A page for notes.")
	_, lines := s.AddIssue("shop", "Notes\nand more", "A page for notes.")
	_, nothing := s.AddIssue("shop", "Notes", " \n ")

	if !errors.Is(empty, store.ErrTitle) || !errors.Is(lines, store.ErrTitle) || !errors.Is(nothing, store.ErrDescription) {
		t.Errorf("AddIssue = %v, %v and %v, want %v twice and %v", empty, lines, nothing, store.ErrTitle, store.ErrDescription)
	}
	if _, err := os.Stat(filepath.Join(root, "projects", "shop", "issues")); err == nil {
		t.Error("an issue was written although every one was refused")
	}
}

func TestAddIssueNeedsAProjectTheStoreHolds(t *testing.T) {
	s, _ := shop(t)

	_, missing := s.AddIssue("blog", "Notes", "A page for notes.")
	_, name := s.AddIssue("../shop", "Notes", "A page for notes.")

	if !errors.Is(missing, store.ErrNoProject) || !errors.Is(name, store.ErrName) {
		t.Errorf("AddIssue = %v and %v, want %v and %v", missing, name, store.ErrNoProject, store.ErrName)
	}
}

func TestDescriptionIsReadBackAsWritten(t *testing.T) {
	s, _ := shop(t)
	want := "A page for notes.\n\n- with a title\n"
	issue, err := s.AddIssue("shop", "Notes", want)
	if err != nil {
		t.Fatalf("AddIssue = %v", err)
	}

	got, err := s.Description("shop", issue.Number)

	if err != nil || got != want {
		t.Errorf("Description = %q, %v, want %q", got, err, want)
	}
}

func TestDescriptionNeedsAnIssueTheProjectHolds(t *testing.T) {
	s, _ := shop(t)

	_, missing := s.Description("shop", "007")
	_, name := s.Description("../shop", "001")
	_, number := s.Description("shop", "../001")

	if !errors.Is(missing, store.ErrNoIssue) || !errors.Is(name, store.ErrName) || !errors.Is(number, store.ErrNumber) {
		t.Errorf("Description = %v, %v and %v, want %v, %v and %v",
			missing, name, number, store.ErrNoIssue, store.ErrName, store.ErrNumber)
	}
}

// sketch writes a file sketch.txt with the given content into a folder of its own and returns its path.
func sketch(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "sketch.txt")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestAddInputCopiesTheDocumentToTheIssue(t *testing.T) {
	s, root := shop(t)
	issue, err := s.AddIssue("shop", "Notes", "A page for notes.")
	if err != nil {
		t.Fatalf("AddIssue = %v", err)
	}
	file := sketch(t, "a box")

	if err := s.AddInput("shop", issue.Number, file); err != nil {
		t.Fatalf("AddInput = %v", err)
	}

	dir, _ := s.InputDir("shop", issue.Number)
	got, err := os.ReadFile(filepath.Join(dir, "sketch.txt"))
	if want := filepath.Join(root, "projects", "shop", "issues", "001", "input"); err != nil || string(got) != "a box" || dir != want {
		t.Errorf("the document reads %q, %v in %s, want %q in %s", got, err, dir, "a box", want)
	}
	if original, _ := os.ReadFile(file); string(original) != "a box" {
		t.Error("the original file was changed")
	}
}

func TestAddInputRefusesASecondDocumentOfTheSameName(t *testing.T) {
	s, _ := shop(t)
	issue, _ := s.AddIssue("shop", "Notes", "A page for notes.")
	if err := s.AddInput("shop", issue.Number, sketch(t, "a box")); err != nil {
		t.Fatalf("AddInput = %v", err)
	}

	err := s.AddInput("shop", issue.Number, sketch(t, "a circle"))

	dir, _ := s.InputDir("shop", issue.Number)
	kept, _ := os.ReadFile(filepath.Join(dir, "sketch.txt"))
	if !errors.Is(err, store.ErrInputExists) || string(kept) != "a box" {
		t.Errorf("AddInput = %v with the document %q, want %v and the first document kept", err, kept, store.ErrInputExists)
	}
}

func TestAddInputRefusesWhatIsNoFile(t *testing.T) {
	s, _ := shop(t)
	issue, _ := s.AddIssue("shop", "Notes", "A page for notes.")

	folder := s.AddInput("shop", issue.Number, t.TempDir())
	missing := s.AddInput("shop", issue.Number, filepath.Join(t.TempDir(), "no-such-file.txt"))

	if !errors.Is(folder, store.ErrInput) || !errors.Is(missing, os.ErrNotExist) {
		t.Errorf("AddInput = %v for a folder and %v for a missing file, want %v and a file that does not exist", folder, missing, store.ErrInput)
	}
}

func TestAddInputNeedsAnIssueTheProjectHolds(t *testing.T) {
	s, root := shop(t)
	file := sketch(t, "a box")

	missing := s.AddInput("shop", "007", file)
	name := s.AddInput("../shop", "001", file)
	number := s.AddInput("shop", "../001", file)

	if !errors.Is(missing, store.ErrNoIssue) || !errors.Is(name, store.ErrName) || !errors.Is(number, store.ErrNumber) {
		t.Errorf("AddInput = %v, %v and %v, want %v, %v and %v", missing, name, number, store.ErrNoIssue, store.ErrName, store.ErrNumber)
	}
	if _, err := os.Stat(filepath.Join(root, "projects", "shop", "issues")); err == nil {
		t.Error("a folder was written although every call was refused")
	}
}

func TestAddInputTakesADocumentOfUpToTenMegabytes(t *testing.T) {
	s, _ := shop(t)
	issue, _ := s.AddIssue("shop", "Notes", "A page for notes.")
	const limit = 10 << 20
	atLimit, above := sketch(t, ""), sketch(t, "")
	if err := os.Truncate(atLimit, limit); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(above, limit+1); err != nil {
		t.Fatal(err)
	}

	tooLarge := s.AddInput("shop", issue.Number, above)
	fits := s.AddInput("shop", issue.Number, atLimit)

	if !errors.Is(tooLarge, store.ErrInputTooLarge) || fits != nil {
		t.Errorf("AddInput = %v for one byte above the limit and %v at the limit, want %v and no error", tooLarge, fits, store.ErrInputTooLarge)
	}
}

func TestSaveIssueChecksEveryValue(t *testing.T) {
	cases := []struct {
		name   string
		change func(*store.Issue)
		want   error
	}{
		{"a number of 7 digits", func(i *store.Issue) { i.Number = "1000000" }, store.ErrNumber},
		{"no title", func(i *store.Issue) { i.Title = "" }, store.ErrTitle},
		{"a title of two lines", func(i *store.Issue) { i.Title = "Notes\nand more" }, store.ErrTitle},
		{"a title with a space around it", func(i *store.Issue) { i.Title = " Notes " }, store.ErrTitle},
		{"a title of 121 characters", func(i *store.Issue) { i.Title = strings.Repeat("ä", 121) }, store.ErrTitle},
		{"no state", func(i *store.Issue) { i.State = "" }, store.ErrState},
		{"a state that is none", func(i *store.Issue) { i.State = "fertig" }, store.ErrState},
		{"a branch that is not one of Mosaic", func(i *store.Issue) { i.Branch = "main" }, store.ErrBranch},
		{"a branch that starts with a hyphen", func(i *store.Issue) { i.Branch = "--force" }, store.ErrBranch},
		{"a branch of 256 characters", func(i *store.Issue) { i.Branch = "mosaic/001-" + strings.Repeat("a", 245) }, store.ErrBranch},
		{"a pull request without https", func(i *store.Issue) { i.PullRequest = "http://example.com/pull/1" }, store.ErrPullRequest},
		{"a pull request that starts with a hyphen", func(i *store.Issue) { i.PullRequest = "--repo=x" }, store.ErrPullRequest},
		{"a pull request with a space", func(i *store.Issue) { i.PullRequest = "https://example.com/pull/1 --web" }, store.ErrPullRequest},
		{"a pull request of 256 characters", func(i *store.Issue) { i.PullRequest = "https://" + strings.Repeat("a", 248) }, store.ErrPullRequest},
	}
	for _, c := range cases {
		root := t.TempDir()
		issue := store.Issue{Number: "001", Title: "Notes", State: store.StateEntered}
		c.change(&issue)

		err := store.Open(root).SaveIssue("shop", issue)

		if entries, _ := os.ReadDir(root); !errors.Is(err, c.want) || len(entries) != 0 {
			t.Errorf("%s: SaveIssue = %v with %d entries in the store, want %v and nothing written", c.name, err, len(entries), c.want)
		}
	}
}

func TestSaveIssueTakesTheLongestValuesThatAreAllowed(t *testing.T) {
	issue := store.Issue{
		Number:      "999999",
		Title:       strings.Repeat("ä", 120),
		State:       store.StateBuilt,
		Branch:      "mosaic/999999-" + strings.Repeat("a", 241),
		PullRequest: "https://" + strings.Repeat("a", 247),
	}

	if err := store.Open(t.TempDir()).SaveIssue("shop", issue); err != nil {
		t.Errorf("SaveIssue = %v, want the issue accepted", err)
	}
}

func TestAddIssueLimitsTheLengthOfTitleAndDescription(t *testing.T) {
	s, _ := shop(t)

	_, title := s.AddIssue("shop", strings.Repeat("a", 121), "A page for notes.")
	_, description := s.AddIssue("shop", "Notes", strings.Repeat("ä", 100001))
	longest, err := s.AddIssue("shop", strings.Repeat("a", 120), strings.Repeat("ä", 100000))

	if !errors.Is(title, store.ErrTitle) || !errors.Is(description, store.ErrDescription) || err != nil || longest.Number != "001" {
		t.Errorf("AddIssue = %v for a long title, %v for a long description and %v at the limits, want %v, %v and no error",
			title, description, err, store.ErrTitle, store.ErrDescription)
	}
}

func TestAddInputTakesAtMostTwentyDocuments(t *testing.T) {
	s, _ := shop(t)
	issue, _ := s.AddIssue("shop", "Notes", "A page for notes.")
	for i := range 20 {
		path := filepath.Join(t.TempDir(), fmt.Sprintf("sketch-%d.txt", i))
		if err := os.WriteFile(path, []byte("a box"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := s.AddInput("shop", issue.Number, path); err != nil {
			t.Fatalf("document %d: AddInput = %v", i+1, err)
		}
	}

	err := s.AddInput("shop", issue.Number, sketch(t, "one too many"))

	if !errors.Is(err, store.ErrInputCount) {
		t.Errorf("AddInput = %v for the 21st document, want %v", err, store.ErrInputCount)
	}
}
