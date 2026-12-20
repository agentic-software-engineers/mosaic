package project

import (
	"testing"

	"github.com/agentic-software-engineers/mosaic/internal/project"
	"github.com/agentic-software-engineers/mosaic/internal/store"
)

func TestListWritesTheProjectsByNameInColumns(t *testing.T) {
	s := store.Open(t.TempDir())
	for _, p := range []project.Project{
		{Name: "shop", Repo: "https://example.com/team/shop.git", Host: "github", Stack: "plain", Agent: "claude"},
		{Name: "a-long-name", Repo: "https://example.com/team/long.git", Host: "github", Stack: "rust", Agent: "claude"},
	} {
		if err := project.Add(s, p); err != nil {
			t.Fatalf("project.Add = %v", err)
		}
	}

	out, err := call(s, "list")

	want := "a-long-name  rust   https://example.com/team/long.git\n" +
		"shop         plain  https://example.com/team/shop.git\n"
	if err != nil || out != want {
		t.Errorf("project list = %q, %v, want %q", out, err, want)
	}
}

func TestListOfNoProjectsSaysSo(t *testing.T) {
	out, err := call(store.Open(t.TempDir()), "list")

	if want := "No projects.\n"; err != nil || out != want {
		t.Errorf("project list = %q, %v, want %q and no error", out, err, want)
	}
}

func TestListTakesNoFurtherWord(t *testing.T) {
	_, err := call(store.Open(t.TempDir()), "list", "shop")

	if want := "wrong use of the command: it takes no value and got 1 (usage: project list)"; err == nil || err.Error() != want {
		t.Errorf("project list shop = %v, want %q", err, want)
	}
}
