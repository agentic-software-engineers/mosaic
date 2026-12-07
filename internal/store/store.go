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
	"io/fs"
	"os"
	"path/filepath"
)

// Store is the folder Mosaic keeps its files in.
type Store struct {
	root string
}

// Open is the store in the given folder. The folder need not exist yet.
func Open(root string) *Store {
	return &Store{root: root}
}

// WorkDir is the project folder a run of the project works in.
func (s *Store) WorkDir(project string) (string, error) {
	if !projectName.MatchString(project) {
		return "", ErrName
	}
	return filepath.Join(s.root, "work", project), nil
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

// writeJSON writes a value as a JSON file.
func writeJSON(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "    ")
	if err != nil {
		return err
	}
	return write(path, append(data, '\n'))
}

// write writes a file and makes the folders above it.
func write(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

// readJSON reads a JSON file into a value.
func readJSON(path string, value any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, value)
}
