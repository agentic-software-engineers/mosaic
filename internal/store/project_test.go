package store_test

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/agentic-software-engineers/mosaic/internal/store"
)

func TestSaveProjectWritesItsFile(t *testing.T) {
	root := t.TempDir()
	s := store.Open(root)
	p := store.Project{
		Name:    "shop",
		Repo:    "git@example.com:team/shop.git",
		Stack:   "laravel-php",
		Ports:   map[string]int{"app": 10001},
		Options: map[string]string{"kit": "react"},
	}

	if err := s.SaveProject(p); err != nil {
		t.Fatalf("SaveProject = %v", err)
	}

	want := `{
    "name": "shop",
    "repo": "git@example.com:team/shop.git",
    "stack": "laravel-php",
    "ports": {
        "app": 10001
    },
    "options": {
        "kit": "react"
    }
}
`
	got, err := os.ReadFile(filepath.Join(root, "projects", "shop", "project.json"))
	if err != nil || string(got) != want {
		t.Errorf("project.json reads %q, %v, want %q", got, err, want)
	}
}

func TestSaveProjectLeavesOutEmptyLists(t *testing.T) {
	root := t.TempDir()
	s := store.Open(root)

	if err := s.SaveProject(store.Project{Name: "tool", Repo: "git@example.com:team/tool.git", Stack: "rust"}); err != nil {
		t.Fatalf("SaveProject = %v", err)
	}

	want := `{
    "name": "tool",
    "repo": "git@example.com:team/tool.git",
    "stack": "rust"
}
`
	got, err := os.ReadFile(filepath.Join(root, "projects", "tool", "project.json"))
	if err != nil || string(got) != want {
		t.Errorf("project.json reads %q, %v, want %q", got, err, want)
	}
}

func TestProjectIsReadBackAsSaved(t *testing.T) {
	s := store.Open(t.TempDir())
	want := store.Project{
		Name:    "shop",
		Repo:    "git@example.com:team/shop.git",
		Stack:   "laravel-php",
		Ports:   map[string]int{"app": 10001, "vite": 10002},
		Options: map[string]string{"kit": "react"},
	}
	if err := s.SaveProject(want); err != nil {
		t.Fatalf("SaveProject = %v", err)
	}

	got, err := s.Project("shop")

	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Project = %+v, %v, want %+v", got, err, want)
	}
}

func TestProjectThatIsMissingIsNamedSo(t *testing.T) {
	s := store.Open(t.TempDir())

	_, err := s.Project("shop")

	if !errors.Is(err, store.ErrNoProject) || err.Error() != "no such project: shop" {
		t.Errorf("Project = %v, want %q", err, "no such project: shop")
	}
}

func TestSaveProjectRefusesANameThatCannotNameAFolder(t *testing.T) {
	root := t.TempDir()
	s := store.Open(root)
	for _, name := range []string{"", "Shop", "shop 2", "2shop", "../shop", "shop/x"} {
		err := s.SaveProject(store.Project{Name: name, Repo: "git@example.com:team/shop.git", Stack: "laravel-php"})

		if !errors.Is(err, store.ErrName) {
			t.Errorf("name %q: SaveProject = %v, want %v", name, err, store.ErrName)
		}
	}
	if entries, _ := os.ReadDir(root); len(entries) != 0 {
		t.Errorf("the store holds %d entries, want nothing written", len(entries))
	}
}

func TestProjectNameMayHaveSmallLettersDigitsAndHyphens(t *testing.T) {
	s := store.Open(t.TempDir())

	if err := s.SaveProject(store.Project{Name: "shop-2", Repo: "git@example.com:team/shop.git", Stack: "laravel-php"}); err != nil {
		t.Errorf("SaveProject = %v, want the name shop-2 accepted", err)
	}
}

func TestProjectsAreListedByName(t *testing.T) {
	root := t.TempDir()
	s := store.Open(root)
	for _, name := range []string{"shop", "blog"} {
		if err := s.SaveProject(store.Project{Name: name, Repo: "git@example.com:team/" + name + ".git", Stack: "laravel-php"}); err != nil {
			t.Fatalf("SaveProject = %v", err)
		}
	}
	if err := os.MkdirAll(filepath.Join(root, "projects", "empty"), 0o750); err != nil {
		t.Fatal(err)
	}

	projects, err := s.Projects()

	var got []string
	for _, p := range projects {
		got = append(got, p.Name)
	}
	if want := []string{"blog", "shop"}; err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Projects = %v, %v, want %v", got, err, want)
	}
}

func TestProjectsOfANewStoreAreNone(t *testing.T) {
	s := store.Open(filepath.Join(t.TempDir(), "not-yet-there"))

	projects, err := s.Projects()

	if err != nil || len(projects) != 0 {
		t.Errorf("Projects = %v, %v, want none and no error", projects, err)
	}
}

func TestProjectRefusesANameThatCannotNameAFolder(t *testing.T) {
	s := store.Open(t.TempDir())
	for _, name := range []string{"", "Shop", "../shop", "shop/x", "../../etc"} {
		if _, err := s.Project(name); !errors.Is(err, store.ErrName) {
			t.Errorf("name %q: Project = %v, want %v", name, err, store.ErrName)
		}
	}
}
