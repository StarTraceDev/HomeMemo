//go:build production

// 档案目录选择与重连测试。Folder selection and reconnection tests.

package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/StarTraceDev/HomeMemo/internal/location"
)

func TestDirectoryPrompt(t *testing.T) {
	base := t.TempDir()
	settings := filepath.Join(base, "settings")
	parent := filepath.Join(base, "中文 路径")
	if err := os.Mkdir(parent, 0700); err != nil {
		t.Fatal(err)
	}
	ui := folderUI{ask: func(string) bool { return false }, pick: func(string) (string, error) { return parent, nil }}
	if w := ui.open(settings); w != nil {
		t.Fatal("cancelled setup obtained a writer")
	}
	if _, err := os.Stat(settings); !os.IsNotExist(err) {
		t.Fatal("cancelled setup wrote settings")
	}
	ui.ask = func(msg string) bool {
		if msg != confirmFolder {
			t.Fatalf("unexpected prompt %q", msg)
		}
		return true
	}
	first := ui.open(settings)
	if first == nil {
		t.Fatal("folder was not opened")
	}
	defer first.Close()
	ui.pick = func(string) (string, error) { t.Fatal("busy folder cannot be redirected"); return "", nil }
	prompts := 0
	ui.ask = func(msg string) bool {
		prompts++
		if msg != busyFolder || prompts > 2 {
			t.Fatal("wrong busy prompt")
		}
		if prompts == 1 {
			return false
		}
		if err := first.Close(); err != nil {
			t.Fatal(err)
		}
		return true
	}
	if other := ui.open(settings); other != nil {
		t.Fatal("cancel must stop startup")
	}
	second := ui.open(settings)
	if second == nil || prompts != 2 {
		t.Fatal("retry failed")
	}
	if err := second.Close(); err != nil {
		t.Fatal(err)
	}
	folder, err := location.Load(settings)
	if err != nil {
		t.Fatal(err)
	}
	moved := filepath.Join(base, "重连")
	if err := os.Rename(folder.Path, moved); err != nil {
		t.Fatal(err)
	}
	ui.ask = func(msg string) bool {
		if msg != missingFolder {
			t.Fatal(msg)
		}
		return true
	}
	ui.pick = func(string) (string, error) { return moved, nil }
	next := ui.open(settings)
	if next == nil {
		t.Fatal("relocated folder unavailable")
	}
	defer next.Close()
	if _, err := location.Acquire(settings); !errors.Is(err, location.ErrBusy) {
		t.Fatal("relocated folder unlocked")
	}
	if _, err := os.Stat(folder.Path); !os.IsNotExist(err) {
		t.Fatal("missing path recreated")
	}
}
