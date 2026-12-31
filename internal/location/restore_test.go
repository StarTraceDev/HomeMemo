package location

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRestoreDoesNotSwitchReplacedDirectory(t *testing.T) {
	settings, current := setupFolder(t)
	old, err := Acquire(settings)
	if err != nil {
		t.Fatal(err)
	}
	defer old.Close()
	r, err := old.PrepareRestore(strings.Repeat("a", 32))
	if err != nil {
		t.Fatal(err)
	}
	next, err := r.Acquire()
	if err != nil {
		t.Fatal(err)
	}
	if err := next.Close(); err != nil {
		t.Fatal(err)
	}
	path := r.folder.Path
	if err := os.Rename(path, path+"-moved"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(path, "keep")
	if err := os.WriteFile(file, []byte("unchanged"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(path, marker), []byte(r.folder.ID), 0600); err != nil {
		t.Fatal(err)
	}
	next, err = acquireFolder(r.folder)
	if err != nil {
		t.Fatal(err)
	}
	defer next.Close()
	if err := r.Activate(old, next); err == nil {
		t.Fatal("activated replacement")
	}
	if err := r.Close(); err == nil {
		t.Fatal("removed replacement")
	}
	if _, err := os.Stat(file); err != nil {
		t.Fatal(err)
	}
	original, err := Load(settings)
	if err != nil || original.Path != current {
		t.Fatal("original selection lost", err)
	}
}
