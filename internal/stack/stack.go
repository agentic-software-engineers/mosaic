// Package stack knows the stacks Mosaic brings along: which there are, and the files of each in the program.
package stack

import (
	"io/fs"
	"slices"
	"strings"

	"github.com/agentic-software-engineers/mosaic/internal/fault"
	"github.com/agentic-software-engineers/mosaic/internal/project"
	"github.com/agentic-software-engineers/mosaic/stacks"
)

// ErrNoStack is the error for a stack Mosaic does not bring along.
var ErrNoStack = fault.Invalid("the stack of a project is one of: " + strings.Join(Names(), ", "))

// Check checks that Mosaic brings a stack of the given name along.
func Check(name string) error {
	if err := project.CheckStackName(name); err != nil {
		return err
	}
	if !slices.Contains(Names(), name) {
		return ErrNoStack
	}
	return nil
}

// Files is the folder of a stack as it lies in the program: its Dockerfile, its services and what its image is
// built from.
func Files(name string) (fs.FS, error) {
	if err := Check(name); err != nil {
		return nil, err
	}
	return fs.Sub(stacks.Files, name)
}

// Names lists the stacks Mosaic brings along, in the order of their names.
func Names() []string {
	// The folders of the stacks are part of the program: reading them does not fail.
	entries, _ := stacks.Files.ReadDir(".")
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			names = append(names, entry.Name())
		}
	}
	return names
}
