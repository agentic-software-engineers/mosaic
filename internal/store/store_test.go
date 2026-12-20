package store_test

import (
	"os"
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

func TestWritePutsANewFileInThePlaceOfTheOldOneAndLeavesNoOtherFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "issue.json")
	if err := store.Write(path, []byte("the old content, which is longer")); err != nil {
		t.Fatalf("Write = %v", err)
	}

	err := store.Write(path, []byte("the new content"))

	content, _ := os.ReadFile(path)
	info, _ := os.Stat(path)
	entries, _ := os.ReadDir(dir)
	if err != nil || string(content) != "the new content" || info.Mode().Perm() != 0o600 || len(entries) != 1 {
		t.Errorf("Write = %v, the file holds %q with the rights %v among %d files, want the new content, rights of the owner alone and no file beside it", err, content, info.Mode().Perm(), len(entries))
	}
}

func TestWriteThatFailsLeavesWhatWasThereAndNoFileBesideIt(t *testing.T) {
	dir := t.TempDir()
	// A folder that is not empty cannot be replaced by a file: the last step of the writing fails.
	path := filepath.Join(dir, "issue.json")
	if err := store.Write(filepath.Join(path, "kept"), []byte("kept")); err != nil {
		t.Fatalf("Write = %v", err)
	}

	err := store.Write(path, []byte("the new content"))

	kept, _ := os.ReadFile(filepath.Join(path, "kept"))
	entries, _ := os.ReadDir(dir)
	if err == nil || string(kept) != "kept" || len(entries) != 1 {
		t.Errorf("Write = %v, what was there holds %q among %d entries, want an error, the old content and nothing beside it", err, kept, len(entries))
	}
}
