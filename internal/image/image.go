// Package image makes sure that the image of a stack is on this machine: it is built from the files of the stack
// that lie in the program, the first time the stack is used and after every change of them.
package image

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"io/fs"
	"os"

	"github.com/agentic-software-engineers/mosaic/internal/command"
	"github.com/agentic-software-engineers/mosaic/internal/stack"
)

// Name is the name of the image of a stack: mosaic-<stack>:<fingerprint of the files of the stack>. Every change
// of a file gives another name, so an image of this name is always built from the files this program holds.
func Name(stackName string) (string, error) {
	files, err := stack.Files(stackName)
	if err != nil {
		return "", err
	}
	mark, err := fingerprint(files)
	if err != nil {
		return "", err
	}
	return "mosaic-" + stackName + ":" + mark, nil
}

// Ensure makes sure the image of a stack is on this machine and hands back its name. An image that is missing is
// built: built says whether that happened.
func Ensure(ctx context.Context, r command.Runner, stackName string) (name string, built bool, err error) {
	name, err = Name(stackName)
	if err != nil {
		return "", false, err
	}
	// Docker ends with 1 for an image it does not have, and with 1 too when it does not answer: then the build
	// fails and says so.
	inspect := command.Command{Name: "docker", Args: []string{"image", "inspect", "--format", "{{.Id}}", name}}
	found, err := command.Asks(ctx, r, inspect)
	if err != nil {
		return "", false, err
	}
	if found {
		return name, false, nil
	}
	files, err := stack.Files(stackName)
	if err != nil {
		return "", false, err
	}
	if err := build(ctx, r, files, name); err != nil {
		return "", false, err
	}
	return name, true, nil
}

// build writes the files of a stack into a folder of their own, lets Docker build the image from it and removes
// the folder again.
func build(ctx context.Context, r command.Runner, files fs.FS, name string) (err error) {
	dir, err := os.MkdirTemp("", "mosaic-image-")
	if err != nil {
		return err
	}
	defer func() {
		if removed := os.RemoveAll(dir); err == nil {
			err = removed
		}
	}()
	if err := os.CopyFS(dir, files); err != nil {
		return err
	}
	return r.Run(ctx, command.Command{Name: "docker", Args: []string{"build", "--tag", name, dir}})
}

// fingerprint is a short text that stands for the files of a stack: twelve characters that change with every
// change of a name or a content.
func fingerprint(files fs.FS) (string, error) {
	sum := sha256.New()
	// WalkDir visits the files in the order of their names, so the same files always give the same fingerprint.
	err := fs.WalkDir(files, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		content, err := fs.ReadFile(files, path)
		if err != nil {
			return err
		}
		// The length in front of each part keeps a character from moving between a name and a content unseen.
		for _, part := range [][]byte{[]byte(path), content} {
			if err := binary.Write(sum, binary.BigEndian, uint64(len(part))); err != nil {
				return err
			}
			if _, err := sum.Write(part); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", sum.Sum(nil))[:12], nil
}
