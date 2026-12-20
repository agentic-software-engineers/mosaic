package storetest_test

import (
	"testing"

	"github.com/agentic-software-engineers/mosaic/internal/issue"
	"github.com/agentic-software-engineers/mosaic/internal/project"
	"github.com/agentic-software-engineers/mosaic/internal/storetest"
)

func TestShopPassesEveryCheckOfAProject(t *testing.T) {
	if err := storetest.Shop().Check(); err != nil {
		t.Errorf("Check = %v, want the project accepted", err)
	}
}

func TestWithShopHoldsTheProjectAndNoIssue(t *testing.T) {
	s := storetest.WithShop(t)

	held, err := project.Read(s, "shop")
	issues, list := issue.List(s, "shop")

	if err != nil || held != storetest.Shop() || list != nil || len(issues) != 0 {
		t.Errorf("the store holds the project %+v, %v, and the issues %+v, %v, want the shop without an issue", held, err, issues, list)
	}
}

func TestWithIssueHoldsTheProjectWithItsFirstIssue(t *testing.T) {
	s := storetest.WithIssue(t)

	first, err := issue.Read(s, "shop", "001")

	if err != nil || first.Title != "Notes" || first.Branch != "feat/notes" || first.State != issue.StateEntered {
		t.Errorf("the issue 001 reads %+v, %v, want Notes on feat/notes, entered", first, err)
	}
}
