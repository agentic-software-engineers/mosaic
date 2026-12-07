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
var ErrName = errors.New("a project name starts with a small letter and has only small letters, digits and hyphens")

var projectName = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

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

// SaveProject writes a project, new or changed.
func (s *Store) SaveProject(p Project) error {
	if !projectName.MatchString(p.Name) {
		return ErrName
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
