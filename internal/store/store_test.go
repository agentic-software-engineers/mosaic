package store_test

import (
	"path/filepath"
	"testing"

	"github.com/agentic-software-engineers/mosaic/internal/store"
)

func TestPathLiesInTheFolderOfTheStore(t *testing.T) {
	root := t.TempDir()
	s := store.Open(root)

	if got, want := s.Path("projects", "shop", "project.json"), filepath.Join(root, "projects", "shop", "project.json"); got != want {
		t.Errorf("Path = %q, want %q", got, want)
	}
}

func TestFoldersOfAFolderThatIsMissingAreNone(t *testing.T) {
	names, err := store.Folders(filepath.Join(t.TempDir(), "not-yet-there"))

	if err != nil || len(names) != 0 {
		t.Errorf("Folders = %v, %v, want none and no error", names, err)
	}
}

func TestWriteJSONIsReadBackByReadJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "deep", "down", "value.json")
	want := map[string]int{"app": 10001}

	if err := store.WriteJSON(path, want); err != nil {
		t.Fatalf("WriteJSON = %v", err)
	}

	got := map[string]int{}
	if err := store.ReadJSON(path, &got); err != nil || got["app"] != 10001 || len(got) != 1 {
		t.Errorf("ReadJSON = %v, %v, want %v", got, err, want)
	}
}
