package store

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"regexp"
)

// ErrNoProject is the error for a project the store does not hold.
var ErrNoProject = errors.New("no such project")

// ErrName is the error for a project name that cannot name a folder and containers.
var ErrName = errors.New("a project name starts with a small letter, has only small letters, digits and hyphens, and at most 40 characters")

// ErrRepo is the error for a repo address Git cannot be given safely.
var ErrRepo = errors.New("a repo has 3 to 255 characters without spaces and does not start with a hyphen")

// ErrStack is the error for a stack name that is none.
var ErrStack = errors.New("a stack name starts with a small letter, has only small letters, digits and hyphens, and at most 40 characters")

// ErrPorts is the error for ports that are no ports.
var ErrPorts = errors.New("a project has at most 50 ports, each with a name of small letters, digits and underscores and a number from 1 to 65535")

// ErrOptions is the error for options that cannot be passed on safely.
var ErrOptions = errors.New("a project has at most 50 options, each with a name of small letters, digits and underscores and a value of 1 to 255 characters without spaces that does not start with a hyphen")

var (
	projectName = regexp.MustCompile(`^[a-z][a-z0-9-]{0,39}$`)
	// A name of a port or an option.
	entryName = regexp.MustCompile(`^[a-z][a-z0-9_]{0,39}$`)
	// Printable characters without a space, the first of them no hyphen: safe as one argument of a command.
	repoAddress = regexp.MustCompile(`^[!-,.-~][!-~]{2,254}$`)
	optionValue = regexp.MustCompile(`^[!-,.-~][!-~]{0,254}$`)
)

// maxEntries is the highest count of ports and of options of a project.
const maxEntries = 50

// Project is one program Mosaic builds.
type Project struct {
	Name string `json:"name"`
	// Repo is the address Git clones the project from.
	Repo  string `json:"repo"`
	Stack string `json:"stack"`
	// Ports are the ports the application asked for, by name. Every run gets the same.
	Ports map[string]int `json:"ports,omitempty"`
	// Options are what the stack lets the developer choose, by name.
	Options map[string]string `json:"options,omitempty"`
}

// check checks every value of a project.
func (p Project) check() error {
	if !projectName.MatchString(p.Name) {
		return ErrName
	}
	if !repoAddress.MatchString(p.Repo) {
		return ErrRepo
	}
	if !projectName.MatchString(p.Stack) {
		return ErrStack
	}
	if len(p.Ports) > maxEntries {
		return ErrPorts
	}
	for name, port := range p.Ports {
		if !entryName.MatchString(name) || port < 1 || port > 65535 {
			return ErrPorts
		}
	}
	if len(p.Options) > maxEntries {
		return ErrOptions
	}
	for name, value := range p.Options {
		if !entryName.MatchString(name) || !optionValue.MatchString(value) {
			return ErrOptions
		}
	}
	return nil
}

// SaveProject writes a project, new or changed.
func (s *Store) SaveProject(p Project) error {
	if err := p.check(); err != nil {
		return err
	}
	return writeJSON(filepath.Join(s.projectDir(p.Name), "project.json"), p)
}

// Project reads the project of the given name.
func (s *Store) Project(name string) (Project, error) {
	var p Project
	if !projectName.MatchString(name) {
		return p, ErrName
	}
	err := readJSON(filepath.Join(s.projectDir(name), "project.json"), &p)
	if errors.Is(err, fs.ErrNotExist) {
		return p, fmt.Errorf("%w: %s", ErrNoProject, name)
	}
	return p, err
}

// Projects reads every project, in the order of their names.
func (s *Store) Projects() ([]Project, error) {
	names, err := folders(filepath.Join(s.root, "projects"))
	if err != nil {
		return nil, err
	}
	var projects []Project
	for _, name := range names {
		p, err := s.Project(name)
		// A folder without a project file holds no project.
		if errors.Is(err, ErrNoProject) {
			continue
		}
		if err != nil {
			return nil, err
		}
		projects = append(projects, p)
	}
	return projects, nil
}
