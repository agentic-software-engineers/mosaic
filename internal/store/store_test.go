package store_test

import (
	"path/filepath"
	"testing"

	"github.com/agentic-software-engineers/mosaic/internal/store"
)

func TestWorkDirLiesInTheFolderOfTheStore(t *testing.T) {
	root := t.TempDir()
	s := store.Open(root)

	if got, want := s.WorkDir("shop"), filepath.Join(root, "work", "shop"); got != want {
		t.Errorf("WorkDir = %q, want %q", got, want)
	}
}
