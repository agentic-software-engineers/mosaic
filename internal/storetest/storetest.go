// Package storetest holds what the tests of Mosaic start from: the project shop, and a store that holds it, with
// or without its first issue.
package storetest

import (
	"testing"

	"github.com/agentic-software-engineers/mosaic/internal/issue"
	"github.com/agentic-software-engineers/mosaic/internal/project"
	"github.com/agentic-software-engineers/mosaic/internal/store"
)

// Shop is the project the tests work with. It passes every check.
func Shop() project.Project {
	return project.Project{
		Name:  "shop",
		Repo:  "https://example.com/team/shop.git",
		Host:  "github",
		Stack: "plain",
		Agent: "claude",
	}
}

// WithShop is a new store that holds the project shop. Its folder is what Path of the store hands back.
func WithShop(t *testing.T) *store.Store {
	t.Helper()
	s := store.Open(t.TempDir())
	if err := project.Add(s, Shop()); err != nil {
		t.Fatalf("project.Add = %v", err)
	}
	return s
}

// WithIssue is a new store that holds the project shop with the issue 001: "Notes", on the branch feat/notes.
func WithIssue(t *testing.T) *store.Store {
	t.Helper()
	s := WithShop(t)
	if _, err := issue.Add(s, "shop", "Notes", "A page for notes.", "feat/notes"); err != nil {
		t.Fatalf("issue.Add = %v", err)
	}
	return s
}
