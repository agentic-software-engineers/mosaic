package project_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/agentic-software-engineers/mosaic/internal/agent"
	"github.com/agentic-software-engineers/mosaic/internal/fault"
	"github.com/agentic-software-engineers/mosaic/internal/host"
	"github.com/agentic-software-engineers/mosaic/internal/project"
	"github.com/agentic-software-engineers/mosaic/internal/store"
)

func TestSaveWritesItsFile(t *testing.T) {
	root := t.TempDir()
	s := store.Open(root)
	p := project.Project{
		Name:    "shop",
		Repo:    "https://example.com/team/shop.git",
		Host:    "github",
		Stack:   "laravel-php",
		Agent:   "claude",
		Options: map[string]string{"kit": "react"},
	}

	if err := project.Save(s, p); err != nil {
		t.Fatalf("Save = %v", err)
	}

	want := `{
    "name": "shop",
    "repo": "https://example.com/team/shop.git",
    "host": "github",
    "stack": "laravel-php",
    "agent": "claude",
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

func TestSaveLeavesOutEmptyLists(t *testing.T) {
	root := t.TempDir()
	s := store.Open(root)

	if err := project.Save(s, project.Project{Name: "tool", Repo: "https://example.com/team/tool.git", Host: "github", Stack: "rust", Agent: "claude"}); err != nil {
		t.Fatalf("Save = %v", err)
	}

	want := `{
    "name": "tool",
    "repo": "https://example.com/team/tool.git",
    "host": "github",
    "stack": "rust",
    "agent": "claude"
}
`
	got, err := os.ReadFile(filepath.Join(root, "projects", "tool", "project.json"))
	if err != nil || string(got) != want {
		t.Errorf("project.json reads %q, %v, want %q", got, err, want)
	}
}

func TestProjectIsReadBackAsSaved(t *testing.T) {
	s := store.Open(t.TempDir())
	want := project.Project{
		Name:    "shop",
		Repo:    "https://example.com/team/shop.git",
		Host:    "github",
		Stack:   "laravel-php",
		Agent:   "claude",
		Options: map[string]string{"kit": "react"},
	}
	if err := project.Save(s, want); err != nil {
		t.Fatalf("Save = %v", err)
	}

	got, err := project.Read(s, "shop")

	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Read = %+v, %v, want %+v", got, err, want)
	}
}

func TestProjectThatIsMissingIsNamedSo(t *testing.T) {
	s := store.Open(t.TempDir())

	_, err := project.Read(s, "shop")

	if !errors.Is(err, project.ErrNoProject) || err.Error() != "no such project: shop" {
		t.Errorf("Read = %v, want %q", err, "no such project: shop")
	}
}

func TestSaveRefusesANameThatCannotNameAFolder(t *testing.T) {
	root := t.TempDir()
	s := store.Open(root)
	for _, name := range []string{"", "Shop", "shop 2", "2shop", "../shop", "shop/x"} {
		err := project.Save(s, project.Project{Name: name, Repo: "https://example.com/team/shop.git", Host: "github", Stack: "laravel-php", Agent: "claude"})

		if !errors.Is(err, project.ErrName) {
			t.Errorf("name %q: Save = %v, want %v", name, err, project.ErrName)
		}
	}
	if entries, _ := os.ReadDir(root); len(entries) != 0 {
		t.Errorf("the store holds %d entries, want nothing written", len(entries))
	}
}

func TestProjectNameMayHaveSmallLettersDigitsAndHyphens(t *testing.T) {
	s := store.Open(t.TempDir())

	if err := project.Save(s, project.Project{Name: "shop-2", Repo: "https://example.com/team/shop.git", Host: "github", Stack: "laravel-php", Agent: "claude"}); err != nil {
		t.Errorf("Save = %v, want the name shop-2 accepted", err)
	}
}

func TestProjectsAreListedByName(t *testing.T) {
	root := t.TempDir()
	s := store.Open(root)
	for _, name := range []string{"shop", "blog"} {
		if err := project.Save(s, project.Project{Name: name, Repo: "https://example.com/team/" + name + ".git", Host: "github", Stack: "laravel-php", Agent: "claude"}); err != nil {
			t.Fatalf("Save = %v", err)
		}
	}
	if err := os.MkdirAll(filepath.Join(root, "projects", "empty"), 0o750); err != nil {
		t.Fatal(err)
	}

	projects, err := project.List(s)

	var got []string
	for _, p := range projects {
		got = append(got, p.Name)
	}
	if want := []string{"blog", "shop"}; err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("List = %v, %v, want %v", got, err, want)
	}
}

func TestProjectsOfANewStoreAreNone(t *testing.T) {
	s := store.Open(filepath.Join(t.TempDir(), "not-yet-there"))

	projects, err := project.List(s)

	if err != nil || len(projects) != 0 {
		t.Errorf("List = %v, %v, want none and no error", projects, err)
	}
}

func TestProjectRefusesANameThatCannotNameAFolder(t *testing.T) {
	s := store.Open(t.TempDir())
	for _, name := range []string{"", "Shop", "../shop", "shop/x", "../../etc"} {
		if _, err := project.Read(s, name); !errors.Is(err, project.ErrName) {
			t.Errorf("name %q: Read = %v, want %v", name, err, project.ErrName)
		}
	}
}

func TestAddWritesANewProject(t *testing.T) {
	s := store.Open(t.TempDir())

	if err := project.Add(s, valid()); err != nil {
		t.Fatalf("Add = %v", err)
	}

	got, err := project.Read(s, "shop")
	if err != nil || !reflect.DeepEqual(got, valid()) {
		t.Errorf("Read = %+v, %v, want %+v", got, err, valid())
	}
}

func TestAddNeverWritesOverAProject(t *testing.T) {
	s := store.Open(t.TempDir())
	if err := project.Add(s, valid()); err != nil {
		t.Fatalf("Add = %v", err)
	}
	second := valid()
	second.Repo = "https://example.com/other/shop.git"

	err := project.Add(s, second)

	got, _ := project.Read(s, "shop")
	if !errors.Is(err, project.ErrExists) || err.Error() != "a project of this name exists: shop" {
		t.Errorf("Add = %v, want %q", err, "a project of this name exists: shop")
	}
	if !reflect.DeepEqual(got, valid()) {
		t.Errorf("the project is now %+v, want it as it was: %+v", got, valid())
	}
}

func TestAddChecksTheProjectBeforeItWrites(t *testing.T) {
	root := t.TempDir()
	wrong := valid()
	wrong.Repo = "--upload-pack=x"

	err := project.Add(store.Open(root), wrong)

	if entries, _ := os.ReadDir(root); !errors.Is(err, project.ErrRepo) || len(entries) != 0 {
		t.Errorf("Add = %v with %d entries in the store, want %v and nothing written", err, len(entries), project.ErrRepo)
	}
}

// valid is a project that passes every check.
func valid() project.Project {
	return project.Project{
		Name:    "shop",
		Repo:    "https://example.com/team/shop.git",
		Host:    "github",
		Stack:   "laravel-php",
		Agent:   "claude",
		Options: map[string]string{"kit": "react"},
	}
}

// many is a list of the given count of options with valid names.
func many(count int, value string) map[string]string {
	entries := make(map[string]string, count)
	for i := range count {
		entries[fmt.Sprintf("entry_%d", i)] = value
	}
	return entries
}

func TestSaveChecksEveryValue(t *testing.T) {
	cases := []struct {
		name   string
		change func(*project.Project)
		want   error
	}{
		{"a name of 41 characters", func(p *project.Project) { p.Name = strings.Repeat("a", 41) }, project.ErrName},
		{"no repo", func(p *project.Project) { p.Repo = "" }, project.ErrRepo},
		{"a repo that is only the start of an address", func(p *project.Project) { p.Repo = "https://" }, project.ErrRepo},
		{"a repo of 256 characters", func(p *project.Project) { p.Repo = "https://" + strings.Repeat("a", 248) }, project.ErrRepo},
		{"a repo with a space", func(p *project.Project) { p.Repo = "https://example.com/team/shop --upload-pack=x" }, project.ErrRepo},
		{"a repo that starts with a hyphen", func(p *project.Project) { p.Repo = "--upload-pack=x" }, project.ErrRepo},
		{"a repo with a line break", func(p *project.Project) { p.Repo = "https://example.com/team/shop\nx" }, project.ErrRepo},
		{"a repo over SSH", func(p *project.Project) { p.Repo = "git@example.com:team/shop.git" }, project.ErrRepo},
		{"a repo over SSH with its scheme", func(p *project.Project) { p.Repo = "ssh://git@example.com/team/shop.git" }, project.ErrRepo},
		{"a repo without encryption", func(p *project.Project) { p.Repo = "http://example.com/team/shop.git" }, project.ErrRepo},
		{"a repo that is a folder", func(p *project.Project) { p.Repo = "/home/user/shop" }, project.ErrRepo},
		{"no host", func(p *project.Project) { p.Host = "" }, project.ErrHost},
		{"a host Mosaic has no way to", func(p *project.Project) { p.Host = "gitlab" }, project.ErrHost},
		{"a host with a capital letter", func(p *project.Project) { p.Host = "GitHub" }, project.ErrHost},
		{"a host that is the name of a machine", func(p *project.Project) { p.Host = "github.com" }, project.ErrHost},
		{"a host that starts with a hyphen", func(p *project.Project) { p.Host = "--upload-pack=x" }, project.ErrHost},
		{"no stack", func(p *project.Project) { p.Stack = "" }, project.ErrStack},
		{"a stack with a capital letter", func(p *project.Project) { p.Stack = "Laravel" }, project.ErrStack},
		{"no agent", func(p *project.Project) { p.Agent = "" }, project.ErrAgent},
		{"an agent Mosaic has no way to", func(p *project.Project) { p.Agent = "codex" }, project.ErrAgent},
		{"an agent with a capital letter", func(p *project.Project) { p.Agent = "Claude" }, project.ErrAgent},
		{"an agent that is the name of a model", func(p *project.Project) { p.Agent = "claude-fable-5-2" }, project.ErrAgent},
		{"an agent that starts with a hyphen", func(p *project.Project) { p.Agent = "--print" }, project.ErrAgent},
		{"an option without a value", func(p *project.Project) { p.Options["kit"] = "" }, project.ErrOptions},
		{"an option that starts with a hyphen", func(p *project.Project) { p.Options["kit"] = "--force" }, project.ErrOptions},
		{"an option with a space", func(p *project.Project) { p.Options["kit"] = "react blank" }, project.ErrOptions},
		{"an option of 256 characters", func(p *project.Project) { p.Options["kit"] = strings.Repeat("a", 256) }, project.ErrOptions},
		{"an option with a name that is none", func(p *project.Project) { p.Options["Kit-Name"] = "react" }, project.ErrOptions},
		{"51 options", func(p *project.Project) { p.Options = many(51, "x") }, project.ErrOptions},
	}
	for _, c := range cases {
		root := t.TempDir()
		p := valid()
		c.change(&p)

		err := project.Save(store.Open(root), p)

		if entries, _ := os.ReadDir(root); !errors.Is(err, c.want) || len(entries) != 0 {
			t.Errorf("%s: Save = %v with %d entries in the store, want %v and nothing written", c.name, err, len(entries), c.want)
		}
	}
}

func TestSaveTakesTheLongestValuesThatAreAllowed(t *testing.T) {
	p := valid()
	p.Name = strings.Repeat("a", 40)
	p.Repo = "https://" + strings.Repeat("a", 247)
	p.Stack = strings.Repeat("a", 40)
	p.Options = many(50, strings.Repeat("a", 255))

	if err := project.Save(store.Open(t.TempDir()), p); err != nil {
		t.Errorf("Save = %v, want the project accepted", err)
	}
}

func TestWorkDirLiesInTheFolderOfTheStore(t *testing.T) {
	root := t.TempDir()

	got, err := project.WorkDir(store.Open(root), "shop")

	if want := filepath.Join(root, "work", "shop"); err != nil || got != want {
		t.Errorf("WorkDir = %q, %v, want %q", got, err, want)
	}
}

func TestDirAndWorkDirRefuseANameThatCannotNameAFolder(t *testing.T) {
	s := store.Open(t.TempDir())

	for _, name := range []string{"", "../shop", "shop/x", "Shop"} {
		dir, dirErr := project.Dir(s, name)
		work, workErr := project.WorkDir(s, name)
		if !errors.Is(dirErr, project.ErrName) || !errors.Is(workErr, project.ErrName) || dir != "" || work != "" {
			t.Errorf("name %q: Dir = %q, %v and WorkDir = %q, %v, want no folder and %v for both",
				name, dir, dirErr, work, workErr, project.ErrName)
		}
	}
}

func TestEveryErrorOfAProjectHasItsKind(t *testing.T) {
	kinds := map[error]error{
		project.ErrNoProject: fault.ErrNotExist,
		project.ErrExists:    fault.ErrExists,
		project.ErrName:      fault.ErrInvalid,
		project.ErrRepo:      fault.ErrInvalid,
		project.ErrHost:      fault.ErrInvalid,
		project.ErrAgent:     fault.ErrInvalid,
		project.ErrStack:     fault.ErrInvalid,
		project.ErrOptions:   fault.ErrInvalid,
	}
	for err, kind := range kinds {
		if !errors.Is(err, kind) {
			t.Errorf("%q is not of the kind %q", err, kind)
		}
	}
	if _, err := project.Read(store.Open(t.TempDir()), "shop"); !errors.Is(err, fault.ErrNotExist) {
		t.Errorf("Read of a missing project = %v, want an error of the kind %q", err, fault.ErrNotExist)
	}
}

func TestTheErrorOfAHostNamesEveryKindThereIs(t *testing.T) {
	want := "the Git host of a project is one of: " + strings.Join(host.Names(), ", ")

	if project.ErrHost.Error() != want {
		t.Errorf("ErrHost reads %q, want %q", project.ErrHost, want)
	}
}

func TestTheErrorOfAnAgentNamesEveryAgentThereIs(t *testing.T) {
	want := "the agent of a project is one of: " + strings.Join(agent.Names(), ", ")

	if project.ErrAgent.Error() != want {
		t.Errorf("ErrAgent reads %q, want %q", project.ErrAgent, want)
	}
}

func TestAProjectTakesEveryAgentThereIs(t *testing.T) {
	for _, name := range agent.Names() {
		p := valid()
		p.Agent = name

		if err := p.Check(); err != nil {
			t.Errorf("agent %q: Check = %v, want the project accepted", name, err)
		}
	}
}

func TestAProjectTakesEveryKindOfHostThereIs(t *testing.T) {
	for _, name := range host.Names() {
		p := valid()
		p.Host = name

		if err := p.Check(); err != nil {
			t.Errorf("host %q: Check = %v, want the project accepted", name, err)
		}
	}
}

func TestTheRulesOfAProjectCanBeAskedFromOutside(t *testing.T) {
	cases := []struct {
		rule string
		is   func(string) bool
		text string
		want bool
	}{
		{"stack name", project.IsStackName, "laravel-php", true},
		{"stack name", project.IsStackName, "a" + strings.Repeat("b", 39), true},
		{"stack name", project.IsStackName, "a" + strings.Repeat("b", 40), false},
		{"stack name", project.IsStackName, "", false},
		{"stack name", project.IsStackName, "../laravel-php", false},
		{"entry name", project.IsEntryName, "pg_admin2", true},
		{"entry name", project.IsEntryName, "pg-admin", false},
		{"entry name", project.IsEntryName, "App", false},
		{"entry name", project.IsEntryName, "", false},
		{"option value", project.IsOptionValue, "react", true},
		{"option value", project.IsOptionValue, strings.Repeat("a", 255), true},
		{"option value", project.IsOptionValue, strings.Repeat("a", 256), false},
		{"option value", project.IsOptionValue, "--force", false},
		{"option value", project.IsOptionValue, "no kit", false},
		{"option value", project.IsOptionValue, "", false},
	}
	for _, c := range cases {
		if got := c.is(c.text); got != c.want {
			t.Errorf("%q is a %s: %v, want %v", c.text, c.rule, got, c.want)
		}
	}
}
