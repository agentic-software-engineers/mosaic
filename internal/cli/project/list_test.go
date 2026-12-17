package project

import (
	"testing"

	"github.com/agentic-software-engineers/mosaic/internal/project"
	"github.com/agentic-software-engineers/mosaic/internal/store"
)

func TestListWritesTheProjectsByNameInColumns(t *testing.T) {
	s := store.Open(t.TempDir())
	for _, p := range []project.Project{
		{Name: "shop", Repo: "https://example.com/team/shop.git", Host: "github", Stack: "laravel-php", Agent: "claude"},
		{Name: "a-long-name", Repo: "https://example.com/team/long.git", Host: "github", Stack: "rust", Agent: "claude"},
	} {
		if err := project.Add(s, p); err != nil {
			t.Fatalf("project.Add = %v", err)
		}
	}

	out, err := call(s, "list")

	want := "a-long-name  rust         https://example.com/team/long.git\n" +
		"shop         laravel-php  https://example.com/team/shop.git\n"
	if err != nil || out != want {
		t.Errorf("project list = %q, %v, want %q", out, err, want)
	}
}

func TestListOfNoProjectsWritesNothing(t *testing.T) {
	out, err := call(store.Open(t.TempDir()), "list")

	if err != nil || out != "" {
		t.Errorf("project list = %q, %v, want no output and no error", out, err)
	}
}

func TestListTakesNoFurtherWord(t *testing.T) {
	_, err := call(store.Open(t.TempDir()), "list", "shop")

	if want := `unknown command "shop" for "project list"`; err == nil || err.Error() != want {
		t.Errorf("project list shop = %v, want %q", err, want)
	}
}
