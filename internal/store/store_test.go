package store_test

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/agentic-software-engineers/mosaic/internal/store"
)

func TestWorkDirLiesInTheFolderOfTheStore(t *testing.T) {
	root := t.TempDir()
	s := store.Open(root)

	got, err := s.WorkDir("shop")

	if want := filepath.Join(root, "work", "shop"); err != nil || got != want {
		t.Errorf("WorkDir = %q, %v, want %q", got, err, want)
	}
}

func TestWorkDirRefusesANameThatCannotNameAFolder(t *testing.T) {
	s := store.Open(t.TempDir())

	for _, name := range []string{"", "../shop", "shop/x", "Shop"} {
		if dir, err := s.WorkDir(name); !errors.Is(err, store.ErrName) || dir != "" {
			t.Errorf("name %q: WorkDir = %q, %v, want no folder and %v", name, dir, err, store.ErrName)
		}
	}
}
