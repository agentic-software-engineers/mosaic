package issue

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/agentic-software-engineers/mosaic/internal/cli"
	"github.com/agentic-software-engineers/mosaic/internal/issue"
	"github.com/agentic-software-engineers/mosaic/internal/project"
	"github.com/agentic-software-engineers/mosaic/internal/store"
)

// call runs mosaic issue with the given words over the given store and hands back what it wrote.
func call(s *store.Store, args ...string) (string, error) {
	var out bytes.Buffer
	group := New(&cli.App{Out: &out, Store: s})
	group.SilenceErrors = true
	group.SilenceUsage = true
	group.SetArgs(args)
	err := group.Execute()
	return out.String(), err
}

// shop is a store that holds the project shop.
func shop(t *testing.T) *store.Store {
	t.Helper()
	s := store.Open(t.TempDir())
	if err := project.Add(s, project.Project{Name: "shop", Repo: "https://example.com/team/shop.git", Host: "github", Stack: "plain", Agent: "claude"}); err != nil {
		t.Fatalf("project.Add = %v", err)
	}
	return s
}

// document writes a file of the given name into a folder of its own and returns its path.
func document(t *testing.T, name string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte("a box"), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestAddEntersAnIssueWithItsDocuments(t *testing.T) {
	s := shop(t)

	out, err := call(s, "add", "shop", "--title", "Notes", "--description", "A page for notes.\n\n- with a title", "--branch", "feat/notes",
		"--input", document(t, "sketch.txt"), "--input", document(t, "concept.md"))

	if err != nil || out != "✓ Issue 001 of shop is entered\n" {
		t.Fatalf("issue add = %q, %v, want the issue 001 named as entered", out, err)
	}
	entered, _ := issue.Read(s, "shop", "001")
	description, _ := issue.Description(s, "shop", "001")
	documents, _ := issue.Inputs(s, "shop", "001")
	if entered.Title != "Notes" || entered.State != issue.StateEntered || entered.Branch != "feat/notes" || description != "A page for notes.\n\n- with a title" {
		t.Errorf("the issue is %+v with the description %q, want the title, the state entered, the branch and the text as given", entered, description)
	}
	if want := []string{"concept.md", "sketch.txt"}; !reflect.DeepEqual(documents, want) {
		t.Errorf("the documents are %v, want %v", documents, want)
	}
}

func TestAddGivesTheNextNumber(t *testing.T) {
	s := shop(t)
	if _, err := call(s, "add", "shop", "--title", "Notes", "--description", "A page for notes.", "--branch", "feat/notes"); err != nil {
		t.Fatalf("issue add = %v", err)
	}

	out, err := call(s, "add", "shop", "--title", "Edit notes", "--description", "Notes can be changed.", "--branch", "feat/notes")

	if err != nil || out != "✓ Issue 002 of shop is entered\n" {
		t.Errorf("issue add = %q, %v, want the issue 002 named as entered", out, err)
	}
}

func TestAddRefusesWhatIsWrongAndEntersNothing(t *testing.T) {
	folder := t.TempDir()
	cases := []struct {
		name string
		args []string
		want error
	}{
		{"a project Mosaic does not hold", []string{"add", "blog", "--title", "Notes", "--description", "x", "--branch", "feat/notes"}, project.ErrNoProject},
		{"a project name that cannot name a folder", []string{"add", "../shop", "--title", "Notes", "--description", "x", "--branch", "feat/notes"}, project.ErrName},
		{"an empty title", []string{"add", "shop", "--title", "", "--description", "x", "--branch", "feat/notes"}, issue.ErrTitle},
		{"a title of two lines", []string{"add", "shop", "--title", "Notes\nand more", "--description", "x", "--branch", "feat/notes"}, issue.ErrTitle},
		{"a description of spaces", []string{"add", "shop", "--title", "Notes", "--description", "  ", "--branch", "feat/notes"}, issue.ErrDescription},
		{"the main branch", []string{"add", "shop", "--title", "Notes", "--description", "x", "--branch", "main"}, issue.ErrBranch},
		{"a branch with a type that is none", []string{"add", "shop", "--title", "Notes", "--description", "x", "--branch", "feature/notes"}, issue.ErrBranch},
		{"a document that is missing", []string{"add", "shop", "--title", "Notes", "--description", "x", "--branch", "feat/notes", "--input", filepath.Join(folder, "missing.txt")}, os.ErrNotExist},
		{"a document that is a folder", []string{"add", "shop", "--title", "Notes", "--description", "x", "--branch", "feat/notes", "--input", folder}, issue.ErrInput},
		{"two documents of the same name", []string{"add", "shop", "--title", "Notes", "--description", "x", "--branch", "feat/notes", "--input", document(t, "sketch.txt"), "--input", document(t, "sketch.txt")}, issue.ErrInputExists},
		{"a wrong document behind a right one", []string{"add", "shop", "--title", "Notes", "--description", "x", "--branch", "feat/notes", "--input", document(t, "sketch.txt"), "--input", folder}, issue.ErrInput},
	}
	for _, c := range cases {
		s := shop(t)

		out, err := call(s, c.args...)

		if issues, _ := issue.List(s, "shop"); !errors.Is(err, c.want) || out != "" || len(issues) != 0 {
			t.Errorf("%s: issue add = %q, %v with %d issues, want %v and nothing entered", c.name, out, err, len(issues), c.want)
		}
	}
}

func TestAddNeedsItsProjectItsTitleItsDescriptionAndItsBranch(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"no project", []string{"add", "--title", "Notes", "--description", "x", "--branch", "feat/notes"}, "wrong use of the command: it takes 1 value and got 0 (usage: issue add <project>)"},
		{"no description", []string{"add", "shop", "--title", "Notes", "--branch", "feat/notes"}, "wrong use of the command: it needs --description (usage: issue add <project>)"},
		{"no branch", []string{"add", "shop", "--title", "Notes", "--description", "x"}, "wrong use of the command: it needs --branch (usage: issue add <project>)"},
		{"nothing but the project", []string{"add", "shop"}, "wrong use of the command: it needs --title, --description, --branch (usage: issue add <project>)"},
		{"a switch the command does not have", []string{"add", "shop", "--title", "Notes", "--description", "x", "--branch", "feat/notes", "--file", "issue.md"}, "wrong use of the command: unknown flag: --file (usage: issue add <project>)"},
	}
	for _, c := range cases {
		s := shop(t)

		_, err := call(s, c.args...)

		if issues, _ := issue.List(s, "shop"); err == nil || err.Error() != c.want || len(issues) != 0 {
			t.Errorf("%s: issue add = %v with %d issues, want %q and nothing entered", c.name, err, len(issues), c.want)
		}
	}
}
