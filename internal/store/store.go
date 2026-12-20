// Package store is the folder Mosaic keeps its files in, and the reading and writing of files in it.
//
//	projects/<name>/project.json
//	projects/<name>/issues/<number>/issue.json
//	projects/<name>/issues/<number>/issue.md
//	projects/<name>/issues/<number>/input/
//	projects/<name>/issues/<number>/runs/<n>/
//	work/<name>/
//	work/<name>.lock
//	logs/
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

// Path is a path inside the folder of the store. Whoever calls it has checked the parts it is made of.
func (s *Store) Path(parts ...string) string {
	return filepath.Join(append([]string{s.root}, parts...)...)
}

// Folders lists the names of the folders in a folder, in the order of their names. A folder that is missing has
// none.
func Folders(path string) ([]string, error) {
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

// WriteJSON writes a value as a JSON file.
func WriteJSON(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "    ")
	if err != nil {
		return err
	}
	return Write(path, append(data, '\n'))
}

// Write writes a file and makes the folders above it. The content goes into a file beside it first, which then
// takes the name: under the name lies the old file or the new one, never a part of one.
func Write(path string, data []byte) (err error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	// Only the owner reads and writes a file made this way.
	beside, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, os.Remove(beside.Name()))
		}
	}()
	// Sync puts the content on the disk before the name changes.
	_, err = beside.Write(data)
	if err = errors.Join(err, beside.Sync(), beside.Close()); err != nil {
		return err
	}
	return os.Rename(beside.Name(), path)
}

// ReadJSON reads a JSON file into a value.
func ReadJSON(path string, value any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, value)
}
