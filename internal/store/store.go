// Package store keeps what Mosaic knows as files in one folder: the projects, their issues and the runs.
//
//	projects/<name>/project.json
//	projects/<name>/issues/<number>/issue.json
//	projects/<name>/issues/<number>/issue.md
//	projects/<name>/issues/<number>/input/
//	projects/<name>/issues/<number>/runs/<n>/
//	work/<name>/
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
)

// ErrNoProject is the error for a project the store does not hold.
var ErrNoProject = errors.New("no such project")

// ErrName is the error for a project name that cannot name a folder and containers.
var ErrName = errors.New("a project name starts with a small letter and has only small letters, digits and hyphens")

var projectName = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

// Store is the folder Mosaic keeps its files in.
type Store struct {
	root string
}

// Open is the store in the given folder. The folder need not exist yet.
func Open(root string) *Store {
	return &Store{root: root}
}

// WorkDir is the project folder a run of the project works in.
func (s *Store) WorkDir(project string) string {
	return filepath.Join(s.root, "work", project)
}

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
	dir := s.projectDir(p.Name)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	data, err := json.MarshalIndent(p, "", "    ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "project.json"), append(data, '\n'), 0o600)
}

// Project reads the project of the given name.
func (s *Store) Project(name string) (Project, error) {
	var p Project
	data, err := os.ReadFile(filepath.Join(s.projectDir(name), "project.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return p, fmt.Errorf("%w: %s", ErrNoProject, name)
	}
	if err != nil {
		return p, err
	}
	return p, json.Unmarshal(data, &p)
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

func (s *Store) projectDir(name string) string {
	return filepath.Join(s.root, "projects", name)
}

// folders lists the names of the folders in a folder, in the order of their names. A folder that is missing has
// none.
func folders(path string) ([]string, error) {
	entries, err := os.ReadDir(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var names []string
	for _, entry := range entries {
		if entry.IsDir() {
			names = append(names, entry.Name())
		}
	}
	return names, nil
}
