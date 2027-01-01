// 备份恢复与目录切换测试。Backup restoration and folder activation tests.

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

func TestInterruptedCopyRestart(t *testing.T) {
	settings, source := setupFolder(t)
	old, err := Acquire(settings)
	if err != nil {
		t.Fatal(err)
	}
	parent := t.TempDir()
	partial, err := old.PrepareCopy(parent)
	if err != nil {
		t.Fatal(err)
	}
	old.Close() // 模拟进程退出，跳过清理。Simulate exit without deferred cleanup.
	current, err := Load(settings)
	if err != nil || current.Path != source {
		t.Fatal(current, err)
	}
	if Save(settings, partial.folder.Path, current.ID) == nil {
		t.Fatal("accepted incomplete archive")
	}
	old, err = Acquire(settings)
	if err != nil {
		t.Fatal(err)
	}
	defer old.Close()
	retry, err := old.PrepareCopy(parent)
	if err != nil {
		t.Fatal(err)
	}
	defer retry.Close()
	if retry.folder.Path == partial.folder.Path || !partial.unchanged() {
		t.Fatal("overwrote partial archive")
	}
}
