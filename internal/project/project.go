// Package project keeps the projects Mosaic builds: what a project is, the check of its values, and its file in the
// store.
package project

import (
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"slices"
	"strings"

	"github.com/agentic-software-engineers/mosaic/internal/fault"
	"github.com/agentic-software-engineers/mosaic/internal/store"
)

// ErrNoProject is the error for a project the store does not hold.
var ErrNoProject = fault.NotExist("no such project")

// ErrExists is the error for a second project of the same name.
var ErrExists = fault.Exists("a project of this name exists")

// ErrName is the error for a project name that cannot name a folder and containers.
var ErrName = fault.Invalid("a project name starts with a small letter, has only small letters, digits and hyphens, and at most 40 characters")

// ErrRepo is the error for a repo that is not given as an https address.
var ErrRepo = fault.Invalid("a repo is an https address of at most 255 characters without spaces")

// ErrHost is the error for a Git host Mosaic has no way to.
var ErrHost = fault.Invalid("the Git host of a project is one of: " + strings.Join(hosts, ", "))

// ErrStack is the error for a stack name that is none.
var ErrStack = fault.Invalid("a stack name starts with a small letter, has only small letters, digits and hyphens, and at most 40 characters")

// ErrOptions is the error for options that cannot be passed on safely.
var ErrOptions = fault.Invalid("a project has at most 50 options, each with a name of small letters, digits and underscores and a value of 1 to 255 characters without spaces that does not start with a hyphen")

var (
	projectName = regexp.MustCompile(`^[a-z][a-z0-9-]{0,39}$`)
	// A name of an option.
	entryName = regexp.MustCompile(`^[a-z][a-z0-9_]{0,39}$`)
	// An https address of printable characters without a space, 255 at most.
	repoAddress = regexp.MustCompile(`^https://[!-~]{1,247}$`)
	// Printable characters without a space, the first of them no hyphen: safe as one argument of a command.
	optionValue = regexp.MustCompile(`^[!-,.-~][!-~]{0,254}$`)
)

// hosts are the kinds of Git host Mosaic has a way to. A project names exactly one of them.
var hosts = []string{"github"}

// MaxEntries is the highest count of options of a project.
const MaxEntries = 50

// Project is one program Mosaic builds.
type Project struct {
	Name string `json:"name"`
	// Repo is the address Git clones the project from.
	Repo string `json:"repo"`
	// Host is the kind of Git host the repo lies at: it says how Mosaic signs in, pushes and opens a pull request.
	Host  string `json:"host"`
	Stack string `json:"stack"`
	// Options are what the stack lets the developer choose, by name.
	Options map[string]string `json:"options,omitempty"`
}

// Check checks every value of a project.
func (p Project) Check() error {
	if !projectName.MatchString(p.Name) {
		return ErrName
	}
	if !repoAddress.MatchString(p.Repo) {
		return ErrRepo
	}
	if !slices.Contains(hosts, p.Host) {
		return ErrHost
	}
	if !projectName.MatchString(p.Stack) {
		return ErrStack
	}
	if len(p.Options) > MaxEntries {
		return ErrOptions
	}
	for name, value := range p.Options {
		if !entryName.MatchString(name) || !optionValue.MatchString(value) {
			return ErrOptions
		}
	}
	return nil
}

// CheckName checks the name of a project.
func CheckName(name string) error {
	if !projectName.MatchString(name) {
		return ErrName
	}
	return nil
}

// Hosts lists the kinds of Git host a project can name.
func Hosts() []string {
	return slices.Clone(hosts)
}

// IsStackName reports whether a text can name a stack.
func IsStackName(name string) bool {
	return projectName.MatchString(name)
}

// IsEntryName reports whether a text can name an option.
func IsEntryName(name string) bool {
	return entryName.MatchString(name)
}

// IsOptionValue reports whether a text can be the value of an option.
func IsOptionValue(value string) bool {
	return optionValue.MatchString(value)
}

// Add writes a new project. A project of the same name is never written over.
func Add(s *store.Store, p Project) error {
	if err := p.Check(); err != nil {
		return err
	}
	_, err := Read(s, p.Name)
	if err == nil {
		return fmt.Errorf("%w: %s", ErrExists, p.Name)
	}
	if !errors.Is(err, ErrNoProject) {
		return err
	}
	return Save(s, p)
}

// Save writes a project, new or changed.
func Save(s *store.Store, p Project) error {
	if err := p.Check(); err != nil {
		return err
	}
	return store.WriteJSON(s.Path("projects", p.Name, "project.json"), p)
}

// Read reads the project of the given name.
func Read(s *store.Store, name string) (Project, error) {
	var p Project
	if err := CheckName(name); err != nil {
		return p, err
	}
	err := store.ReadJSON(s.Path("projects", name, "project.json"), &p)
	if errors.Is(err, fs.ErrNotExist) {
		return p, fmt.Errorf("%w: %s", ErrNoProject, name)
	}
	return p, err
}

// List reads every project, in the order of their names.
func List(s *store.Store) ([]Project, error) {
	names, err := store.Folders(s.Path("projects"))
	if err != nil {
		return nil, err
	}
	var projects []Project
	for _, name := range names {
		p, err := Read(s, name)
		// A folder that holds no project is left out.
		if errors.Is(err, ErrNoProject) || errors.Is(err, ErrName) {
			continue
		}
		if err != nil {
			return nil, err
		}
		projects = append(projects, p)
	}
	return projects, nil
}

// Dir is the folder of a project in the store.
func Dir(s *store.Store, name string) (string, error) {
	if err := CheckName(name); err != nil {
		return "", err
	}
	return s.Path("projects", name), nil
}

// WorkDir is the project folder a run of the project works in.
func WorkDir(s *store.Store, name string) (string, error) {
	if err := CheckName(name); err != nil {
		return "", err
	}
	return s.Path("work", name), nil
}
