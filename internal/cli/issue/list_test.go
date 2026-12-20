package issue

import (
	"errors"
	"testing"

	"github.com/agentic-software-engineers/mosaic/internal/issue"
	"github.com/agentic-software-engineers/mosaic/internal/project"
	"github.com/agentic-software-engineers/mosaic/internal/storetest"
)

func TestListWritesTheIssuesByNumberInColumns(t *testing.T) {
	s := storetest.WithShop(t)
	first, err := issue.Add(s, "shop", "Notes", "A page for notes.", "feat/notes")
	if err != nil {
		t.Fatalf("issue.Add = %v", err)
	}
	if _, err := issue.Add(s, "shop", "Edit notes", "Notes can be changed.", "feat/notes"); err != nil {
		t.Fatalf("issue.Add = %v", err)
	}
	first.State = issue.StateBuilding
	if err := issue.Save(s, "shop", first); err != nil {
		t.Fatalf("issue.Save = %v", err)
	}

	out, err := call(s, "list", "shop")

	want := "001  building  Notes\n" +
		"002  entered   Edit notes\n"
	if err != nil || out != want {
		t.Errorf("issue list = %q, %v, want %q", out, err, want)
	}
}

func TestListOfAProjectWithoutIssuesSaysSo(t *testing.T) {
	out, err := call(storetest.WithShop(t), "list", "shop")

	if want := "No issues.\n"; err != nil || out != want {
		t.Errorf("issue list = %q, %v, want %q and no error", out, err, want)
	}
}

func TestListNeedsAProjectMosaicHolds(t *testing.T) {
	_, missing := call(storetest.WithShop(t), "list", "blog")
	_, unnamed := call(storetest.WithShop(t), "list")

	if !errors.Is(missing, project.ErrNoProject) {
		t.Errorf("issue list blog = %v, want %v", missing, project.ErrNoProject)
	}
	if want := "wrong use of the command: it takes 1 value and got 0 (usage: issue list <project>)"; unnamed == nil || unnamed.Error() != want {
		t.Errorf("issue list = %v, want %q", unnamed, want)
	}
}
