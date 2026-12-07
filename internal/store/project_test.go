package store_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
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

// valid is a project that passes every check.
func valid() store.Project {
	return store.Project{
		Name:    "shop",
		Repo:    "git@example.com:team/shop.git",
		Stack:   "laravel-php",
		Ports:   map[string]int{"app": 10001},
		Options: map[string]string{"kit": "react"},
	}
}

// many is a list of the given count of entries with valid names.
func many[V any](count int, value V) map[string]V {
	entries := make(map[string]V, count)
	for i := range count {
		entries[fmt.Sprintf("entry_%d", i)] = value
	}
	return entries
}

func TestSaveProjectChecksEveryValue(t *testing.T) {
	cases := []struct {
		name   string
		change func(*store.Project)
		want   error
	}{
		{"a name of 41 characters", func(p *store.Project) { p.Name = strings.Repeat("a", 41) }, store.ErrName},
		{"no repo", func(p *store.Project) { p.Repo = "" }, store.ErrRepo},
		{"a repo of 2 characters", func(p *store.Project) { p.Repo = "ab" }, store.ErrRepo},
		{"a repo of 256 characters", func(p *store.Project) { p.Repo = strings.Repeat("a", 256) }, store.ErrRepo},
		{"a repo with a space", func(p *store.Project) { p.Repo = "team/shop --upload-pack=x" }, store.ErrRepo},
		{"a repo that starts with a hyphen", func(p *store.Project) { p.Repo = "--upload-pack=x" }, store.ErrRepo},
		{"a repo with a line break", func(p *store.Project) { p.Repo = "team/shop\nx" }, store.ErrRepo},
		{"no stack", func(p *store.Project) { p.Stack = "" }, store.ErrStack},
		{"a stack with a capital letter", func(p *store.Project) { p.Stack = "Laravel" }, store.ErrStack},
		{"a port of 0", func(p *store.Project) { p.Ports["app"] = 0 }, store.ErrPorts},
		{"a port of 65536", func(p *store.Project) { p.Ports["app"] = 65536 }, store.ErrPorts},
		{"a port with a name that is none", func(p *store.Project) { p.Ports["APP PORT"] = 10002 }, store.ErrPorts},
		{"51 ports", func(p *store.Project) { p.Ports = many(51, 10001) }, store.ErrPorts},
		{"an option without a value", func(p *store.Project) { p.Options["kit"] = "" }, store.ErrOptions},
		{"an option that starts with a hyphen", func(p *store.Project) { p.Options["kit"] = "--force" }, store.ErrOptions},
		{"an option with a space", func(p *store.Project) { p.Options["kit"] = "react blank" }, store.ErrOptions},
		{"an option of 256 characters", func(p *store.Project) { p.Options["kit"] = strings.Repeat("a", 256) }, store.ErrOptions},
		{"an option with a name that is none", func(p *store.Project) { p.Options["Kit-Name"] = "react" }, store.ErrOptions},
		{"51 options", func(p *store.Project) { p.Options = many(51, "x") }, store.ErrOptions},
	}
	for _, c := range cases {
		root := t.TempDir()
		p := valid()
		c.change(&p)

		err := store.Open(root).SaveProject(p)

		if entries, _ := os.ReadDir(root); !errors.Is(err, c.want) || len(entries) != 0 {
			t.Errorf("%s: SaveProject = %v with %d entries in the store, want %v and nothing written", c.name, err, len(entries), c.want)
		}
	}
}

func TestSaveProjectTakesTheLongestValuesThatAreAllowed(t *testing.T) {
	p := valid()
	p.Name = strings.Repeat("a", 40)
	p.Repo = strings.Repeat("a", 255)
	p.Stack = strings.Repeat("a", 40)
	p.Ports = many(50, 65535)
	p.Options = many(50, strings.Repeat("a", 255))

	if err := store.Open(t.TempDir()).SaveProject(p); err != nil {
		t.Errorf("SaveProject = %v, want the project accepted", err)
	}
}
