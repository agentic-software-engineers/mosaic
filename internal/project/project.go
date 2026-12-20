// Package project keeps the projects Mosaic builds: what a project is, the check of its values, and its file in the
// store.
package project

import (
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"strings"

	"github.com/agentic-software-engineers/mosaic/internal/agent"
	"github.com/agentic-software-engineers/mosaic/internal/fault"
	"github.com/agentic-software-engineers/mosaic/internal/host"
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

// ErrHost is the error for a kind of Git host Mosaic has no way to.
var ErrHost = fault.Invalid("the Git host of a project is one of: " + strings.Join(host.Names(), ", "))

// ErrStack is the error for a stack name that cannot name a folder.
var ErrStack = fault.Invalid("a stack name starts with a small letter, has only small letters, digits and hyphens, and at most 40 characters")

// ErrAgent is the error for an agent Mosaic has no way to.
var ErrAgent = fault.Invalid("the agent of a project is one of: " + strings.Join(agent.Names(), ", "))

var (
	projectName = regexp.MustCompile(`^[a-z][a-z0-9-]{0,39}$`)
	// An https address of printable characters without a space, 255 at most.
	repoAddress = regexp.MustCompile(`^https://[!-~]{1,247}$`)
)

// Project is one program Mosaic builds.
type Project struct {
	Name string `json:"name"`
	// Repo is the address Git clones the project from.
	Repo string `json:"repo"`
	// Host is the kind of Git host the repo lies at, one of host.Names: it says which program holds the sign-in.
	Host  string `json:"host"`
	Stack string `json:"stack"`
	// Agent is the coding agent that builds the issues of the project, one of agent.Names.
	Agent string `json:"agent"`
}

// Check checks every value of a project.
func (p Project) Check() error {
	if !projectName.MatchString(p.Name) {
		return ErrName
	}
	if !repoAddress.MatchString(p.Repo) {
		return ErrRepo
	}
	if _, err := host.Of(p.Host); err != nil {
		return ErrHost
	}
	if err := CheckStackName(p.Stack); err != nil {
		return err
	}
	if _, err := agent.Of(p.Agent); err != nil {
		return ErrAgent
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

// CheckStackName checks the name of a stack.
func CheckStackName(name string) error {
	if !projectName.MatchString(name) {
		return ErrStack
	}
	return nil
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
