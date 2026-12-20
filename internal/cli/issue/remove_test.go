package issue

import (
	"errors"
	"testing"

	"github.com/agentic-software-engineers/mosaic/internal/flow"
	"github.com/agentic-software-engineers/mosaic/internal/issue"
	"github.com/agentic-software-engineers/mosaic/internal/storetest"
)

func TestRemoveDeletesAnIssueAndSaysSo(t *testing.T) {
	s := storetest.WithIssue(t)

	out, err := call(s, "remove", "shop", "001")

	if _, held := issue.Read(s, "shop", "001"); err != nil || out != "✓ Issue 001 of shop is removed\n" || !errors.Is(held, issue.ErrNoIssue) {
		t.Errorf("issue remove = %q, %v and the issue gives %v, want the removal said and the issue deleted", out, err, held)
	}
}

func TestRemoveKeepsAnIssueThatIsBuilt(t *testing.T) {
	s := storetest.WithIssue(t)
	built, _ := issue.Read(s, "shop", "001")
	built.State = issue.StateBuilt
	built.PullRequest = "https://example.com/team/shop/pull/7"
	if err := issue.Save(s, "shop", built); err != nil {
		t.Fatalf("issue.Save = %v", err)
	}

	out, err := call(s, "remove", "shop", "001")

	if _, held := issue.Read(s, "shop", "001"); !errors.Is(err, flow.ErrKept) || out != "" || held != nil {
		t.Errorf("issue remove = %q, %v and the issue gives %v, want %v, nothing said and the issue kept", out, err, held, flow.ErrKept)
	}
}

func TestRemoveNeedsAProjectAndAnIssue(t *testing.T) {
	s := storetest.WithIssue(t)

	_, missing := call(s, "remove", "shop", "007")
	_, unnamed := call(s, "remove", "shop")

	if !errors.Is(missing, issue.ErrNoIssue) {
		t.Errorf("issue remove shop 007 = %v, want %v", missing, issue.ErrNoIssue)
	}
	if want := "wrong use of the command: it takes 2 values and got 1 (usage: issue remove <project> <number>)"; unnamed == nil || unnamed.Error() != want {
		t.Errorf("issue remove shop = %v, want %q", unnamed, want)
	}
}
