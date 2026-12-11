package run

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"

	"github.com/agentic-software-engineers/mosaic/internal/fault"
	"github.com/agentic-software-engineers/mosaic/internal/project"
	"github.com/agentic-software-engineers/mosaic/internal/store"
)

// ErrBusy is the error for a project that is taken: a run of it is going, or it is being added.
var ErrBusy = fault.Busy("this project is being worked on")

// Lock takes a project for one piece of work, a run or its adding, and hands back the function that gives it free
// again. The project need not be saved yet. The operating system holds the lock on the file work/<name>.lock and
// drops it by itself when the program ends.
func Lock(s *store.Store, projectName string) (func() error, error) {
	if err := project.CheckName(projectName); err != nil {
		return nil, err
	}
	path := s.Path("work", projectName+".lock")
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return nil, err
	}
	file, err := os.OpenFile(path, os.O_RDONLY|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	// LOCK_NB: fails at once instead of waiting for the other run.
	err = syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if errors.Is(err, syscall.EWOULDBLOCK) {
		err = fmt.Errorf("%w: %s", ErrBusy, projectName)
	}
	if err != nil {
		return nil, errors.Join(err, file.Close())
	}
	// Closing the file drops the lock.
	return file.Close, nil
}
