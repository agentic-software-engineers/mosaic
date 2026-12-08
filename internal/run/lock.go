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

// ErrBusy is the error for a project that another run has taken.
var ErrBusy = fault.Busy("a run of this project is going")

// Lock takes a project for one run and hands back the function that gives it free again. The operating system
// holds the lock on the file run.lock and drops it by itself when the program ends.
func Lock(s *store.Store, projectName string) (func() error, error) {
	if _, err := project.Read(s, projectName); err != nil {
		return nil, err
	}
	folder, err := project.Dir(s, projectName)
	if err != nil {
		return nil, err
	}
	file, err := os.OpenFile(filepath.Join(folder, "run.lock"), os.O_RDONLY|os.O_CREATE, 0o600)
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
