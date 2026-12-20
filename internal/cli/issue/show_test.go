package issue

import (
	"errors"
	"testing"

	"github.com/agentic-software-engineers/mosaic/internal/issue"
	"github.com/agentic-software-engineers/mosaic/internal/storetest"
)

func TestShowWritesAnIssueThatWasJustEntered(t *testing.T) {
	s := storetest.WithShop(t)
	entered, err := issue.Add(s, "shop", "Notes", "A page for notes.\n\n- with a title\n", "feat/notes")
	if err != nil {
		t.Fatalf("issue.Add = %v", err)
	}

	out, err := call(s, "show", "shop", "001")

	want := "001 Notes\n" +
		"entered, " + entered.Entered.Format("2006-01-02 15:04 MST") + "\n" +
		"branch: feat/notes\n" +
		"\n" +
		"A page for notes.\n\n- with a title\n"
	if err != nil || out != want {
		t.Errorf("issue show = %q, %v, want %q", out, err, want)
	}
}

func TestShowNamesTheBranchThePullRequestAndTheDocuments(t *testing.T) {
	s := storetest.WithShop(t)
	built, err := issue.Add(s, "shop", "Notes", "A page for notes.", "feat/notes")
	if err != nil {
		t.Fatalf("issue.Add = %v", err)
	}
	built.State = issue.StateBuilt
	built.Branch = "feat/notes"
	built.PullRequest = "https://example.com/team/shop/pull/7"
	if err := issue.Save(s, "shop", built); err != nil {
		t.Fatalf("issue.Save = %v", err)
	}
	for _, name := range []string{"sketch.txt", "concept.md"} {
		if err := issue.AddInput(s, "shop", "001", document(t, name)); err != nil {
			t.Fatalf("issue.AddInput = %v", err)
		}
	}

	out, err := call(s, "show", "shop", "001")

	want := "001 Notes\n" +
		"built, " + built.Entered.Format("2006-01-02 15:04 MST") + "\n" +
		"branch: feat/notes\n" +
		"pull request: https://example.com/team/shop/pull/7\n" +
		"documents: concept.md, sketch.txt\n" +
		"\n" +
		"A page for notes.\n"
	if err != nil || out != want {
		t.Errorf("issue show = %q, %v, want %q", out, err, want)
	}
}

func TestShowNeedsAnIssueTheProjectHolds(t *testing.T) {
	s := storetest.WithShop(t)

	_, missing := call(s, "show", "shop", "007")
	_, wrong := call(s, "show", "shop", "../001")
	_, unnamed := call(s, "show", "shop")

	if !errors.Is(missing, issue.ErrNoIssue) || !errors.Is(wrong, issue.ErrNumber) {
		t.Errorf("issue show = %v for 007 and %v for ../001, want %v and %v", missing, wrong, issue.ErrNoIssue, issue.ErrNumber)
	}
	if want := "wrong use of the command: it takes 2 values and got 1 (usage: issue show <project> <number>)"; unnamed == nil || unnamed.Error() != want {
		t.Errorf("issue show shop = %v, want %q", unnamed, want)
	}
}
