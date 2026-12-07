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
func (s *Store) WorkDir(project string) string {
	return filepath.Join(s.root, "work", project)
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
