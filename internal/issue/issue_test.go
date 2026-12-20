package issue_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/agentic-software-engineers/mosaic/internal/fault"
	"github.com/agentic-software-engineers/mosaic/internal/issue"
	"github.com/agentic-software-engineers/mosaic/internal/project"
	"github.com/agentic-software-engineers/mosaic/internal/store"
	"github.com/agentic-software-engineers/mosaic/internal/storetest"
)

func TestSaveWritesItsFile(t *testing.T) {
	root := t.TempDir()
	s := store.Open(root)
	entry := issue.Issue{
		Number:  "001",
		Title:   "Notes",
		State:   issue.StateEntered,
		Branch:  "feat/notes",
		Entered: time.Date(2026, 12, 7, 18, 0, 0, 0, time.UTC),
	}

	if err := issue.Save(s, "shop", entry); err != nil {
		t.Fatalf("Save = %v", err)
	}

	want := `{
    "number": "001",
    "title": "Notes",
    "state": "entered",
    "branch": "feat/notes",
    "entered": "2026-12-07T18:00:00Z"
}
`
	got, err := os.ReadFile(filepath.Join(root, "projects", "shop", "issues", "001", "issue.json"))
	if err != nil || string(got) != want {
		t.Errorf("issue.json reads %q, %v, want %q", got, err, want)
	}
}

func TestSaveRefusesANumberThatIsNoNumber(t *testing.T) {
	root := t.TempDir()
	s := store.Open(root)
	for _, number := range []string{"", "1", "01", "1a2", "../001", "001/x"} {
		err := issue.Save(s, "shop", issue.Issue{Number: number, Title: "Notes", State: issue.StateEntered, Branch: "feat/notes"})

		if !errors.Is(err, issue.ErrNumber) {
			t.Errorf("number %q: Save = %v, want %v", number, err, issue.ErrNumber)
		}
	}
	if entries, _ := os.ReadDir(root); len(entries) != 0 {
		t.Errorf("the store holds %d entries, want nothing written", len(entries))
	}
}

func TestIssueIsReadBackAsSaved(t *testing.T) {
	s := store.Open(t.TempDir())
	want := issue.Issue{
		Number:      "001",
		Title:       "Notes",
		State:       issue.StateBuilt,
		Branch:      "feat/notes",
		PullRequest: "https://example.com/team/shop/pull/1",
		Entered:     time.Date(2026, 12, 7, 18, 0, 0, 0, time.UTC),
	}
	if err := issue.Save(s, "shop", want); err != nil {
		t.Fatalf("Save = %v", err)
	}

	got, err := issue.Read(s, "shop", "001")

	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Read = %+v, %v, want %+v", got, err, want)
	}
}

func TestIssueThatIsMissingIsNamedSo(t *testing.T) {
	s := store.Open(t.TempDir())

	_, err := issue.Read(s, "shop", "007")

	if !errors.Is(err, issue.ErrNoIssue) || err.Error() != "no such issue: 007" {
		t.Errorf("Read = %v, want %q", err, "no such issue: 007")
	}
}

func TestSaveRefusesAProjectNameThatCannotNameAFolder(t *testing.T) {
	root := t.TempDir()
	s := store.Open(root)

	err := issue.Save(s, "../shop", issue.Issue{Number: "001", Title: "Notes", State: issue.StateEntered, Branch: "feat/notes"})

	if entries, _ := os.ReadDir(root); !errors.Is(err, project.ErrName) || len(entries) != 0 {
		t.Errorf("Save = %v with %d entries in the store, want %v and nothing written", err, len(entries), project.ErrName)
	}
}

func TestIssueRefusesNamesAndNumbersThatCannotNameAFolder(t *testing.T) {
	s := store.Open(t.TempDir())

	_, name := issue.Read(s, "../shop", "001")
	_, number := issue.Read(s, "shop", "../001")

	if !errors.Is(name, project.ErrName) || !errors.Is(number, issue.ErrNumber) {
		t.Errorf("Read = %v and %v, want %v and %v", name, number, project.ErrName, issue.ErrNumber)
	}
}

func TestIssuesAreListedByNumber(t *testing.T) {
	s := storetest.WithShop(t)
	root := s.Path()
	for _, number := range []string{"1000", "002", "999", "001"} {
		if err := issue.Save(s, "shop", issue.Issue{Number: number, Title: "Issue " + number, State: issue.StateEntered, Branch: "feat/notes"}); err != nil {
			t.Fatalf("Save = %v", err)
		}
	}
	if err := os.MkdirAll(filepath.Join(root, "projects", "shop", "issues", "notes"), 0o750); err != nil {
		t.Fatal(err)
	}

	issues, err := issue.List(s, "shop")

	var got []string
	for _, entry := range issues {
		got = append(got, entry.Number)
	}
	if want := []string{"001", "002", "999", "1000"}; err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("List = %v, %v, want %v", got, err, want)
	}
}

func TestIssuesOfAProjectWithoutIssuesAreNone(t *testing.T) {
	s := storetest.WithShop(t)

	issues, err := issue.List(s, "shop")

	if err != nil || len(issues) != 0 {
		t.Errorf("List = %v, %v, want none and no error", issues, err)
	}
}

func TestIssuesNeedAProjectTheStoreHolds(t *testing.T) {
	s := storetest.WithShop(t)

	_, missing := issue.List(s, "blog")
	_, name := issue.List(s, "../shop")

	if !errors.Is(missing, project.ErrNoProject) || !errors.Is(name, project.ErrName) {
		t.Errorf("List = %v and %v, want %v and %v", missing, name, project.ErrNoProject, project.ErrName)
	}
}

func TestAddGivesRisingNumbersAndStartsAsEntered(t *testing.T) {
	s := storetest.WithShop(t)

	first, err1 := issue.Add(s, "shop", "  Notes  ", "A page for notes.", "feat/notes")
	second, err2 := issue.Add(s, "shop", "Edit notes", "Notes can be changed.", "feat/notes")

	if err1 != nil || err2 != nil {
		t.Fatalf("Add = %v, %v", err1, err2)
	}
	want := []issue.Issue{
		{Number: "001", Title: "Notes", State: issue.StateEntered, Branch: "feat/notes", Entered: first.Entered},
		{Number: "002", Title: "Edit notes", State: issue.StateEntered, Branch: "feat/notes", Entered: second.Entered},
	}
	got, err := issue.List(s, "shop")
	if err != nil || !reflect.DeepEqual(got, want) || first.Entered.IsZero() {
		t.Errorf("List = %+v, %v, want %+v with a time of entering", got, err, want)
	}
}

func TestAddCountsOnFromTheHighestNumber(t *testing.T) {
	s := storetest.WithShop(t)
	if err := issue.Save(s, "shop", issue.Issue{Number: "041", Title: "Earlier", State: issue.StateBuilt, Branch: "feat/notes"}); err != nil {
		t.Fatalf("Save = %v", err)
	}

	entry, err := issue.Add(s, "shop", "Notes", "A page for notes.", "feat/notes")

	if err != nil || entry.Number != "042" {
		t.Errorf("Add = number %q, %v, want 042", entry.Number, err)
	}
}

func TestAddLeavesANumberThatAnotherCallHasTaken(t *testing.T) {
	s := storetest.WithShop(t)
	// Another call has made the folder of 001 and not written its issue yet.
	taken := filepath.Join(s.Path(), "projects", "shop", "issues", "001")
	if err := os.MkdirAll(taken, 0o750); err != nil {
		t.Fatal(err)
	}

	entry, err := issue.Add(s, "shop", "Notes", "A page for notes.", "feat/notes")

	left, _ := os.ReadDir(taken)
	if err != nil || entry.Number != "002" || len(left) != 0 {
		t.Errorf("Add = %+v, %v, the folder of 001 holds %d files, want the issue 002 and nothing written into 001", entry, err, len(left))
	}
}

func TestAddGivesEveryCallAtTheSameTimeAnIssueOfItsOwn(t *testing.T) {
	s := storetest.WithShop(t)
	const calls = 20
	var all sync.WaitGroup
	for call := range calls {
		all.Go(func() {
			title := fmt.Sprintf("Notes %d", call)
			if _, err := issue.Add(s, "shop", title, "The description of "+title, "feat/notes"); err != nil {
				t.Errorf("Add of %q = %v", title, err)
			}
		})
	}
	all.Wait()

	issues, err := issue.List(s, "shop")
	if err != nil || len(issues) != calls {
		t.Fatalf("List = %d issues, %v, want %d: one for every call", len(issues), err, calls)
	}
	for _, entry := range issues {
		// Title and description of one issue come from one call.
		if description, err := issue.Description(s, "shop", entry.Number); err != nil || description != "The description of "+entry.Title {
			t.Errorf("the issue %s is %q with the description %q, %v, want both of one call", entry.Number, entry.Title, description, err)
		}
	}
}

func TestAddKeepsTheDescriptionAsWritten(t *testing.T) {
	s := storetest.WithShop(t)
	root := s.Path()
	description := "A page for notes.\n\n- with a title\n"

	entry, err := issue.Add(s, "shop", "Notes", description, "feat/notes")

	got, readErr := os.ReadFile(filepath.Join(root, "projects", "shop", "issues", entry.Number, "issue.md"))
	if err != nil || readErr != nil || string(got) != description {
		t.Errorf("Add = %v, issue.md reads %q, %v, want %q", err, got, readErr, description)
	}
}

func TestRemoveDeletesAnIssueWithEverythingThatBelongsToIt(t *testing.T) {
	s := storetest.WithShop(t)
	first, _ := issue.Add(s, "shop", "Notes", "A page for notes.", "feat/notes")
	second, _ := issue.Add(s, "shop", "Edit notes", "Notes can be changed.", "feat/edit-notes")
	if err := issue.AddInput(s, "shop", first.Number, sketch(t, "sketch.txt")); err != nil {
		t.Fatalf("AddInput = %v", err)
	}

	err := issue.Remove(s, "shop", first.Number)

	folder, _ := issue.Dir(s, "shop", first.Number)
	_, gone := os.Stat(folder)
	left, list := issue.List(s, "shop")
	if err != nil || !os.IsNotExist(gone) || list != nil || len(left) != 1 || left[0].Number != second.Number {
		t.Errorf("Remove = %v, the folder gives %v and the issues are %+v, %v, want the folder gone and only the second issue left", err, gone, left, list)
	}
}

func TestRemoveNeedsAnIssueTheProjectHolds(t *testing.T) {
	s := storetest.WithShop(t)

	missing := issue.Remove(s, "shop", "007")
	number := issue.Remove(s, "shop", "../001")
	name := issue.Remove(s, "../shop", "001")

	if !errors.Is(missing, issue.ErrNoIssue) || !errors.Is(number, issue.ErrNumber) || !errors.Is(name, project.ErrName) {
		t.Errorf("Remove = %v, %v and %v, want %v, %v and %v", missing, number, name, issue.ErrNoIssue, issue.ErrNumber, project.ErrName)
	}
}

func TestAddRefusesABranchOfAnotherForm(t *testing.T) {
	s := storetest.WithShop(t)
	root := s.Path()

	_, missing := issue.Add(s, "shop", "Notes", "A page for notes.", "")
	_, main := issue.Add(s, "shop", "Notes", "A page for notes.", "main")
	_, kind := issue.Add(s, "shop", "Notes", "A page for notes.", "feature/notes")

	if !errors.Is(missing, issue.ErrBranch) || !errors.Is(main, issue.ErrBranch) || !errors.Is(kind, issue.ErrBranch) {
		t.Errorf("Add = %v, %v and %v, want %v three times", missing, main, kind, issue.ErrBranch)
	}
	if _, err := os.Stat(filepath.Join(root, "projects", "shop", "issues")); err == nil {
		t.Error("an issue was written although every one was refused")
	}
}

func TestAddRefusesWhatSaysNothing(t *testing.T) {
	s := storetest.WithShop(t)
	root := s.Path()

	_, empty := issue.Add(s, "shop", "  ", "A page for notes.", "feat/notes")
	_, lines := issue.Add(s, "shop", "Notes\nand more", "A page for notes.", "feat/notes")
	_, nothing := issue.Add(s, "shop", "Notes", " \n ", "feat/notes")

	if !errors.Is(empty, issue.ErrTitle) || !errors.Is(lines, issue.ErrTitle) || !errors.Is(nothing, issue.ErrDescription) {
		t.Errorf("Add = %v, %v and %v, want %v twice and %v", empty, lines, nothing, issue.ErrTitle, issue.ErrDescription)
	}
	if _, err := os.Stat(filepath.Join(root, "projects", "shop", "issues")); err == nil {
		t.Error("an issue was written although every one was refused")
	}
}

func TestAddNeedsAProjectTheStoreHolds(t *testing.T) {
	s := storetest.WithShop(t)

	_, missing := issue.Add(s, "blog", "Notes", "A page for notes.", "feat/notes")
	_, name := issue.Add(s, "../shop", "Notes", "A page for notes.", "feat/notes")

	if !errors.Is(missing, project.ErrNoProject) || !errors.Is(name, project.ErrName) {
		t.Errorf("Add = %v and %v, want %v and %v", missing, name, project.ErrNoProject, project.ErrName)
	}
}

func TestTextIsTheTitleAsTheHeadingAndTheDescriptionBelowIt(t *testing.T) {
	entry := issue.Issue{Title: "Notes"}

	got := entry.Text("\nA page for notes.\n\n- with a title\n\n")

	if want := "# Notes\n\nA page for notes.\n\n- with a title\n"; got != want {
		t.Errorf("Text = %q, want %q", got, want)
	}
}

func TestDescriptionIsReadBackAsWritten(t *testing.T) {
	s := storetest.WithShop(t)
	want := "A page for notes.\n\n- with a title\n"
	entry, err := issue.Add(s, "shop", "Notes", want, "feat/notes")
	if err != nil {
		t.Fatalf("Add = %v", err)
	}

	got, err := issue.Description(s, "shop", entry.Number)

	if err != nil || got != want {
		t.Errorf("Description = %q, %v, want %q", got, err, want)
	}
}

func TestDescriptionNeedsAnIssueTheProjectHolds(t *testing.T) {
	s := storetest.WithShop(t)

	_, missing := issue.Description(s, "shop", "007")
	_, name := issue.Description(s, "../shop", "001")
	_, number := issue.Description(s, "shop", "../001")

	if !errors.Is(missing, issue.ErrNoIssue) || !errors.Is(name, project.ErrName) || !errors.Is(number, issue.ErrNumber) {
		t.Errorf("Description = %v, %v and %v, want %v, %v and %v",
			missing, name, number, issue.ErrNoIssue, project.ErrName, issue.ErrNumber)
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
	s := storetest.WithShop(t)
	root := s.Path()
	entry, err := issue.Add(s, "shop", "Notes", "A page for notes.", "feat/notes")
	if err != nil {
		t.Fatalf("Add = %v", err)
	}
	file := sketch(t, "a box")

	if err := issue.AddInput(s, "shop", entry.Number, file); err != nil {
		t.Fatalf("AddInput = %v", err)
	}

	dir, _ := issue.InputDir(s, "shop", entry.Number)
	got, err := os.ReadFile(filepath.Join(dir, "sketch.txt"))
	if want := filepath.Join(root, "projects", "shop", "issues", "001", "input"); err != nil || string(got) != "a box" || dir != want {
		t.Errorf("the document reads %q, %v in %s, want %q in %s", got, err, dir, "a box", want)
	}
	if original, _ := os.ReadFile(file); string(original) != "a box" {
		t.Error("the original file was changed")
	}
}

func TestAddInputRefusesASecondDocumentOfTheSameName(t *testing.T) {
	s := storetest.WithShop(t)
	entry, _ := issue.Add(s, "shop", "Notes", "A page for notes.", "feat/notes")
	if err := issue.AddInput(s, "shop", entry.Number, sketch(t, "a box")); err != nil {
		t.Fatalf("AddInput = %v", err)
	}

	err := issue.AddInput(s, "shop", entry.Number, sketch(t, "a circle"))

	dir, _ := issue.InputDir(s, "shop", entry.Number)
	kept, _ := os.ReadFile(filepath.Join(dir, "sketch.txt"))
	if !errors.Is(err, issue.ErrInputExists) || string(kept) != "a box" {
		t.Errorf("AddInput = %v with the document %q, want %v and the first document kept", err, kept, issue.ErrInputExists)
	}
}

func TestAddInputRefusesWhatIsNoFile(t *testing.T) {
	s := storetest.WithShop(t)
	entry, _ := issue.Add(s, "shop", "Notes", "A page for notes.", "feat/notes")

	folder := issue.AddInput(s, "shop", entry.Number, t.TempDir())
	gone := filepath.Join(t.TempDir(), "no-such-file.txt")
	missing := issue.AddInput(s, "shop", entry.Number, gone)

	want := "no such document: " + gone
	if !errors.Is(folder, issue.ErrInput) || !errors.Is(missing, issue.ErrNoInput) || missing.Error() != want {
		t.Errorf("AddInput = %v for a folder and %v for a missing file, want %v and %q", folder, missing, issue.ErrInput, want)
	}
}

func TestAddInputNeedsAnIssueTheProjectHolds(t *testing.T) {
	s := storetest.WithShop(t)
	root := s.Path()
	file := sketch(t, "a box")

	missing := issue.AddInput(s, "shop", "007", file)
	name := issue.AddInput(s, "../shop", "001", file)
	number := issue.AddInput(s, "shop", "../001", file)

	if !errors.Is(missing, issue.ErrNoIssue) || !errors.Is(name, project.ErrName) || !errors.Is(number, issue.ErrNumber) {
		t.Errorf("AddInput = %v, %v and %v, want %v, %v and %v", missing, name, number, issue.ErrNoIssue, project.ErrName, issue.ErrNumber)
	}
	if _, err := os.Stat(filepath.Join(root, "projects", "shop", "issues")); err == nil {
		t.Error("a folder was written although every call was refused")
	}
}

func TestAddInputTakesADocumentOfUpToTenMegabytes(t *testing.T) {
	s := storetest.WithShop(t)
	entry, _ := issue.Add(s, "shop", "Notes", "A page for notes.", "feat/notes")
	const limit = 10 << 20
	atLimit, above := sketch(t, ""), sketch(t, "")
	if err := os.Truncate(atLimit, limit); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(above, limit+1); err != nil {
		t.Fatal(err)
	}

	tooLarge := issue.AddInput(s, "shop", entry.Number, above)
	fits := issue.AddInput(s, "shop", entry.Number, atLimit)

	if !errors.Is(tooLarge, issue.ErrInputTooLarge) || fits != nil {
		t.Errorf("AddInput = %v for one byte above the limit and %v at the limit, want %v and no error", tooLarge, fits, issue.ErrInputTooLarge)
	}
}

func TestSaveChecksEveryValue(t *testing.T) {
	cases := []struct {
		name   string
		change func(*issue.Issue)
		want   error
	}{
		{"a number of 7 digits", func(i *issue.Issue) { i.Number = "1000000" }, issue.ErrNumber},
		{"no title", func(i *issue.Issue) { i.Title = "" }, issue.ErrTitle},
		{"a title of two lines", func(i *issue.Issue) { i.Title = "Notes\nand more" }, issue.ErrTitle},
		{"a title with a space around it", func(i *issue.Issue) { i.Title = " Notes " }, issue.ErrTitle},
		{"a title of 121 characters", func(i *issue.Issue) { i.Title = strings.Repeat("ä", 121) }, issue.ErrTitle},
		{"no state", func(i *issue.Issue) { i.State = "" }, issue.ErrState},
		{"a state that is none", func(i *issue.Issue) { i.State = "fertig" }, issue.ErrState},
		{"a state Mosaic no longer has", func(i *issue.Issue) { i.State = "merged" }, issue.ErrState},
		{"the old word for a broken issue", func(i *issue.Issue) { i.State = "stuck" }, issue.ErrState},
		{"no branch", func(i *issue.Issue) { i.Branch = "" }, issue.ErrBranch},
		{"the main branch", func(i *issue.Issue) { i.Branch = "main" }, issue.ErrBranch},
		{"a branch that starts with a hyphen", func(i *issue.Issue) { i.Branch = "--force" }, issue.ErrBranch},
		{"a branch without a type", func(i *issue.Issue) { i.Branch = "notes" }, issue.ErrBranch},
		{"a branch with a type that is none", func(i *issue.Issue) { i.Branch = "feature/notes" }, issue.ErrBranch},
		{"a branch without a name", func(i *issue.Issue) { i.Branch = "feat/" }, issue.ErrBranch},
		{"a branch with a capital letter", func(i *issue.Issue) { i.Branch = "feat/Notes" }, issue.ErrBranch},
		{"a branch with a second slash", func(i *issue.Issue) { i.Branch = "feat/notes/edit" }, issue.ErrBranch},
		{"a branch with a space", func(i *issue.Issue) { i.Branch = "feat/notes --force" }, issue.ErrBranch},
		{"a branch of 256 characters", func(i *issue.Issue) { i.Branch = "feat/" + strings.Repeat("a", 251) }, issue.ErrBranch},
		{"a pull request without https", func(i *issue.Issue) { i.PullRequest = "http://example.com/pull/1" }, issue.ErrPullRequest},
		{"a pull request that starts with a hyphen", func(i *issue.Issue) { i.PullRequest = "--repo=x" }, issue.ErrPullRequest},
		{"a pull request with a space", func(i *issue.Issue) { i.PullRequest = "https://example.com/pull/1 --web" }, issue.ErrPullRequest},
		{"a pull request of 256 characters", func(i *issue.Issue) { i.PullRequest = "https://" + strings.Repeat("a", 248) }, issue.ErrPullRequest},
	}
	for _, c := range cases {
		root := t.TempDir()
		entry := issue.Issue{Number: "001", Title: "Notes", State: issue.StateEntered, Branch: "feat/notes"}
		c.change(&entry)

		err := issue.Save(store.Open(root), "shop", entry)

		if entries, _ := os.ReadDir(root); !errors.Is(err, c.want) || len(entries) != 0 {
			t.Errorf("%s: Save = %v with %d entries in the store, want %v and nothing written", c.name, err, len(entries), c.want)
		}
	}
}

func TestSaveTakesTheLongestValuesThatAreAllowed(t *testing.T) {
	entry := issue.Issue{
		Number:      "999999",
		Title:       strings.Repeat("ä", 120),
		State:       issue.StateBuilt,
		Branch:      "refactor/" + strings.Repeat("a", 246),
		PullRequest: "https://" + strings.Repeat("a", 247),
	}

	if err := issue.Save(store.Open(t.TempDir()), "shop", entry); err != nil {
		t.Errorf("Save = %v, want the issue accepted", err)
	}
}

func TestAddLimitsTheLengthOfTitleAndDescription(t *testing.T) {
	s := storetest.WithShop(t)

	_, title := issue.Add(s, "shop", strings.Repeat("a", 121), "A page for notes.", "feat/notes")
	_, description := issue.Add(s, "shop", "Notes", strings.Repeat("ä", 100001), "feat/notes")
	longest, err := issue.Add(s, "shop", strings.Repeat("a", 120), strings.Repeat("ä", 100000), "feat/notes")

	if !errors.Is(title, issue.ErrTitle) || !errors.Is(description, issue.ErrDescription) || err != nil || longest.Number != "001" {
		t.Errorf("Add = %v for a long title, %v for a long description and %v at the limits, want %v, %v and no error",
			title, description, err, issue.ErrTitle, issue.ErrDescription)
	}
}

func TestAddInputTakesAtMostTwentyDocuments(t *testing.T) {
	s := storetest.WithShop(t)
	entry, _ := issue.Add(s, "shop", "Notes", "A page for notes.", "feat/notes")
	for i := range 20 {
		path := filepath.Join(t.TempDir(), fmt.Sprintf("sketch-%d.txt", i))
		if err := os.WriteFile(path, []byte("a box"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := issue.AddInput(s, "shop", entry.Number, path); err != nil {
			t.Fatalf("document %d: AddInput = %v", i+1, err)
		}
	}

	err := issue.AddInput(s, "shop", entry.Number, sketch(t, "one too many"))

	if !errors.Is(err, issue.ErrInputCount) {
		t.Errorf("AddInput = %v for the 21st document, want %v", err, issue.ErrInputCount)
	}
}

// documents writes the given count of files with names of their own into one folder and returns their paths.
func documents(t *testing.T, count int) []string {
	t.Helper()
	folder := t.TempDir()
	files := make([]string, count)
	for i := range files {
		files[i] = filepath.Join(folder, fmt.Sprintf("sketch-%02d.txt", i))
		if err := os.WriteFile(files[i], []byte("a box"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return files
}

func TestCheckInputsTakesUpToTwentyFilesWithNamesOfTheirOwn(t *testing.T) {
	none := issue.CheckInputs(nil)
	twenty := issue.CheckInputs(documents(t, 20))
	tooMany := issue.CheckInputs(documents(t, 21))

	if none != nil || twenty != nil || !errors.Is(tooMany, issue.ErrInputCount) {
		t.Errorf("CheckInputs = %v for none, %v for 20 and %v for 21, want only the last refused with %v", none, twenty, tooMany, issue.ErrInputCount)
	}
}

func TestCheckInputsRefusesWhatCannotBeADocument(t *testing.T) {
	folder := t.TempDir()
	tooLarge := sketch(t, "")
	if err := os.Truncate(tooLarge, 10<<20+1); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name  string
		files []string
		want  error
	}{
		{"a file that is missing", []string{filepath.Join(folder, "missing.txt")}, issue.ErrNoInput},
		{"a folder", []string{folder}, issue.ErrInput},
		{"a file above 10 MB", []string{tooLarge}, issue.ErrInputTooLarge},
		{"two files of the same name", []string{sketch(t, "a box"), sketch(t, "a circle")}, issue.ErrInputExists},
		{"a wrong file behind a right one", []string{sketch(t, "a box"), folder}, issue.ErrInput},
	}
	for _, c := range cases {
		if err := issue.CheckInputs(c.files); !errors.Is(err, c.want) {
			t.Errorf("%s: CheckInputs = %v, want %v", c.name, err, c.want)
		}
	}
}

func TestInputsListsTheDocumentsOfAnIssueByName(t *testing.T) {
	s := storetest.WithShop(t)
	entry, _ := issue.Add(s, "shop", "Notes", "A page for notes.", "feat/notes")
	without, err := issue.Inputs(s, "shop", entry.Number)
	if err != nil || len(without) != 0 {
		t.Fatalf("Inputs = %v, %v for an issue without documents, want none", without, err)
	}
	files := documents(t, 3)
	for _, file := range []string{files[2], files[0], files[1]} {
		if err := issue.AddInput(s, "shop", entry.Number, file); err != nil {
			t.Fatalf("AddInput = %v", err)
		}
	}

	names, err := issue.Inputs(s, "shop", entry.Number)

	if want := []string{"sketch-00.txt", "sketch-01.txt", "sketch-02.txt"}; err != nil || !reflect.DeepEqual(names, want) {
		t.Errorf("Inputs = %v, %v, want %v", names, err, want)
	}
}

func TestInputsNeedAnIssueTheProjectHolds(t *testing.T) {
	s := storetest.WithShop(t)

	_, err := issue.Inputs(s, "shop", "007")

	if !errors.Is(err, issue.ErrNoIssue) {
		t.Errorf("Inputs = %v, want %v", err, issue.ErrNoIssue)
	}
}

func TestEveryErrorOfAnIssueHasItsKind(t *testing.T) {
	kinds := map[error]error{
		issue.ErrNoIssue:       fault.ErrNotExist,
		issue.ErrNumber:        fault.ErrInvalid,
		issue.ErrTitle:         fault.ErrInvalid,
		issue.ErrDescription:   fault.ErrInvalid,
		issue.ErrState:         fault.ErrInvalid,
		issue.ErrBranch:        fault.ErrInvalid,
		issue.ErrPullRequest:   fault.ErrInvalid,
		issue.ErrInput:         fault.ErrInvalid,
		issue.ErrInputCount:    fault.ErrInvalid,
		issue.ErrNoInput:       fault.ErrNotExist,
		issue.ErrInputExists:   fault.ErrExists,
		issue.ErrInputTooLarge: fault.ErrTooLarge,
	}
	for err, kind := range kinds {
		if !errors.Is(err, kind) {
			t.Errorf("%q is not of the kind %q", err, kind)
		}
	}
	s := storetest.WithShop(t)
	if _, err := issue.Read(s, "shop", "007"); !errors.Is(err, fault.ErrNotExist) {
		t.Errorf("Read of a missing issue = %v, want an error of the kind %q", err, fault.ErrNotExist)
	}
}
