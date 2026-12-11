package image

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"testing/fstest"
)

// small is a small stack as the tests build it.
func small() fstest.MapFS {
	return fstest.MapFS{
		"Dockerfile":       {Data: []byte("FROM alpine\n")},
		"mosaic":           {Data: []byte("#!/bin/sh\n")},
		"lay/compose.yaml": {Data: []byte("services: {}\n")},
	}
}

func TestFingerprintIsTwelveCharactersThatStayTheSameForTheSameFiles(t *testing.T) {
	first, err1 := fingerprint(small())
	second, err2 := fingerprint(small())

	if err1 != nil || err2 != nil || first != second || !regexp.MustCompile(`^[0-9a-f]{12}$`).MatchString(first) {
		t.Errorf("fingerprint = %q, %v and %q, %v, want the same twelve characters of 0-9 and a-f twice", first, err1, second, err2)
	}
}

func TestFingerprintChangesWithEveryChangeOfTheFiles(t *testing.T) {
	base, err := fingerprint(small())
	if err != nil {
		t.Fatalf("fingerprint = %v", err)
	}
	changes := map[string]func(fstest.MapFS){
		"one more character in a file": func(files fstest.MapFS) { files["mosaic"] = &fstest.MapFile{Data: []byte("#!/bin/sh\n\n")} },
		"another name for a file": func(files fstest.MapFS) {
			files["mosaic.sh"] = files["mosaic"]
			delete(files, "mosaic")
		},
		"a file in another folder": func(files fstest.MapFS) {
			files["compose.yaml"] = files["lay/compose.yaml"]
			delete(files, "lay/compose.yaml")
		},
		"a new file that is empty": func(files fstest.MapFS) { files["notes"] = &fstest.MapFile{} },
		"a file less":              func(files fstest.MapFS) { delete(files, "mosaic") },
		// The same characters in the same order, only the border between a name and its content moves.
		"a character that moves from a name into the content": func(files fstest.MapFS) {
			files["mosai"] = &fstest.MapFile{Data: []byte("c#!/bin/sh\n")}
			delete(files, "mosaic")
		},
		// The same characters in the same order, only the border between two files moves.
		"a line that moves from one file into the next": func(files fstest.MapFS) {
			files["Dockerfile"] = &fstest.MapFile{Data: []byte("FROM alpine\nservices: {}\n")}
			files["lay/compose.yaml"] = &fstest.MapFile{}
		},
	}
	for name, change := range changes {
		files := small()
		change(files)

		changed, err := fingerprint(files)

		if err != nil || changed == base {
			t.Errorf("%s: fingerprint = %q, %v, want another one than %q", name, changed, err, base)
		}
	}
}

func TestUnpackWritesEveryFileOfTheStackIntoTheFolder(t *testing.T) {
	dir := t.TempDir()

	if err := unpack(small(), dir); err != nil {
		t.Fatalf("unpack = %v", err)
	}

	for name, file := range small() {
		got, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || string(got) != string(file.Data) {
			t.Errorf("%s reads %q, %v, want %q", name, got, err, file.Data)
		}
	}
}
