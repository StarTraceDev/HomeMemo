//go:build production

// 安装、目录选择与设置窗口测试。macOS installation, folder selection and preferences tests.

package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/StarTraceDev/HomeMemo/internal/location"
)

func TestMacSetupCancelAndConfirm(t *testing.T) {
	home := t.TempDir()
	parent := filepath.Join(home, "移动 硬盘")
	if err := os.Mkdir(parent, 0700); err != nil {
		t.Fatal(err)
	}
	support := filepath.Join(home, "Library", "Application Support")
	config := filepath.Join(support, "HomeMemo")
	for _, test := range []struct {
		answers []int
		ok      bool
	}{{[]int{2, 0}, false}, {[]int{2, 1}, true}} {
		setup := macSetup{support: support, ask: func(string, string, string, string) int {
			if len(test.answers) == 0 {
				t.Fatal("unexpected prompt")
			}
			val := test.answers[0]
			test.answers = test.answers[1:]
			return val
		}, pick: func(string) string { return parent }}
		if setup.run() != test.ok {
			t.Fatal("incorrect setup result")
		}
		got, err := location.Load(config)
		if err != nil {
			t.Fatal(err)
		}
		if !test.ok {
			items, err := os.ReadDir(parent)
			if err != nil || len(items) > 0 || got.Path != "" {
				t.Fatal("cancel wrote data")
			}
		} else if got.Path != filepath.Join(parent, "HomeMemo Data") || !setup.run() {
			t.Fatal("did not reopen")
		}
	}
}

func TestMacInstallPreservesExistingApp(t *testing.T) {
	base := t.TempDir()
	app := filepath.Join(base, "HomeMemo.app")
	if err := os.Mkdir(app, 0755); err != nil {
		t.Fatal(err)
	}
	s := macSetup{source: filepath.Join(base, "source"), target: app}
	if _, err := s.stageInstall(); !os.IsExist(err) {
		t.Fatal("did not protect the existing app")
	}
}

func TestMacSetupDisconnectAndReconnect(t *testing.T) {
	support := t.TempDir()
	folder := filepath.Join(support, "data")
	config := filepath.Join(support, "HomeMemo")
	if err := location.Save(config, folder, ""); err != nil {
		t.Fatal(err)
	}
	moved := filepath.Join(support, "重连")
	if err := os.Rename(folder, moved); err != nil {
		t.Fatal(err)
	}
	calls := 0
	s := macSetup{support: support, ask: func(title, _, _, _ string) int {
		calls++
		if title != locateOriginal || calls > 1 {
			t.Fatal("unexpected action")
		}
		return 2
	}, pick: func(string) string { return moved }}
	if !s.run() {
		t.Fatal("could not locate moved folder")
	}
	f, err := location.Load(config)
	if err != nil || f.Path != moved {
		t.Fatal("did not remember new path")
	}
	if _, err := os.Stat(folder); !os.IsNotExist(err) {
		t.Fatal("recreated the old folder")
	}
}
