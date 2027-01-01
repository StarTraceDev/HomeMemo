//go:build production

// 安装、目录选择与设置窗口。macOS installation, folder selection and preferences.

package main

/*
#include <stdlib.h>
int showSetup(const char *, const char *, const char *, const char *);
char *chooseDirectory(const char *);
char *storagePanel(const char *, int);
int preferencesPanel(int);
int readOnlyMount(unsigned);
int installExclusive(const char *, const char *);
*/
import "C"

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"github.com/StarTraceDev/HomeMemo/internal/location"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
)

const (
	setupTitle     = "选择数据存放位置 / Data location"
	selectParent   = "选择存放 HomeMemo Data 的文件夹 / Choose the parent folder for HomeMemo Data"
	locateOriginal = "请选择原来的数据文件夹 / Locate the original data folder"
	changeFolder   = "更改位置… / Change…"
	retrySetup     = "重试 / Retry"
)

func askSetup(title, body, action, change string) int {
	a, b, c, d := C.CString(title), C.CString(body), C.CString(action), C.CString(change)
	defer C.free(unsafe.Pointer(a))
	defer C.free(unsafe.Pointer(b))
	defer C.free(unsafe.Pointer(c))
	defer C.free(unsafe.Pointer(d))
	return int(C.showSetup(a, b, c, d))
}

func pickFolder(message string) string {
	prompt := C.CString(message)
	defer C.free(unsafe.Pointer(prompt))
	path := C.chooseDirectory(prompt)
	if path == nil {
		return ""
	}
	defer C.free(unsafe.Pointer(path))
	return C.GoString(path)
}

type macSetup struct {
	support, source, target string
	ask                     func(string, string, string, string) int
	pick                    func(string) string
}

func runDesktop(app *options.App) error {
	exe, err := os.Executable()
	if err != nil {
		return nil
	}
	bundle := filepath.Dir(filepath.Dir(filepath.Dir(exe)))
	packaged := strings.HasSuffix(bundle, ".app") && exe == filepath.Join(bundle, "Contents", "MacOS", "HomeMemo")
	support, err := os.UserConfigDir()
	var disk syscall.Statfs_t
	if err != nil || (packaged && syscall.Statfs(bundle, &disk) != nil) {
		askSetup(setupTitle, "无法读取本机目录。请重新打开应用。 / Reopen the app to access local folders.", "好 / OK", "")
		return nil
	}
	prompted := false
	setup := macSetup{support: support, pick: pickFolder, ask: func(title, body, action, change string) int {
		prompted = true
		return askSetup(title, body, action, change)
	}}
	if packaged && C.readOnlyMount(C.uint(disk.Flags)) != 0 {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil
		}
		setup.source = bundle
		setup.target = filepath.Join(home, "Applications", "HomeMemo.app")
	}
	for setup.run() {
		if prompted {
			// AppKit 已在模态对话框中完成启动。让 Wails 在全新的应用生命周期里注册委托。
			if err := syscall.Exec(exe, []string{exe}, os.Environ()); err != nil {
				askSetup(setupTitle, "设置已保存，请重新打开应用。 / Settings saved. Reopen HomeMemo.", "好 / OK", "")
				return nil
			}
		}
		writer, err := location.Acquire(filepath.Join(support, "HomeMemo"))
		if err != nil {
			if setup.ask(setupTitle, lockMessage(err), retrySetup, "") == 0 {
				return nil
			}
			continue
		}
		db, err := openDatabase(context.Background(), writer)
		if err != nil {
			if setup.ask(setupTitle, databaseMessage(err), retrySetup, "") == 0 {
				return nil
			}
			continue
		}
		access := &Access{}
		access.attach(db)
		bindDesktop(app, access)
		err = wails.Run(app)
		access.detach()
		return errors.Join(err, db.Close())
	}
	return nil
}

func description(path string) string {
	var disk syscall.Statfs_t
	if syscall.Statfs(filepath.Dir(path), &disk) != nil {
		return path
	}
	return fmt.Sprintf("%s\n可用空间 / Available: %.1f GiB", path, float64(disk.Bavail)*float64(disk.Bsize)/(1<<30))
}

func (s macSetup) run() bool {
	settings := filepath.Join(s.support, "HomeMemo")
	path := filepath.Join(s.support, "HomeMemo Data")
	for {
		f, err := location.Load(settings)
		if err != nil {
			if f.ID == "" {
				if s.ask(setupTitle, "无法读取位置设置，请检查权限和设置文件。 / Check the location settings and permissions.", retrySetup, "") == 0 {
					return false
				}
				continue
			}
			switch s.ask(locateOriginal, "原位置不可用。请接回磁盘或选择原文件夹。 / Reconnect the disk or locate the same folder.\n\n"+f.Path, retrySetup, "重新定位… / Locate…") {
			case 0:
				return false
			case 2:
				original := s.pick(locateOriginal)
				if original != "" {
					if err := location.Save(settings, original, f.ID); err != nil {
						msg := saveFailed
						if errors.Is(err, location.ErrBusy) {
							msg = busyFolder
						}
						if s.ask(locateOriginal, msg, retrySetup, "") == 0 {
							return false
						}
					}
				}
			}
			continue
		}
		if f.ID != "" && s.target == "" {
			return true
		}
		action, change := "确认 / Confirm", changeFolder
		if f.ID != "" {
			path, change = f.Path, ""
		}
		body := "数据文件夹 / Data folder\n" + description(path)
		if s.target != "" {
			action = "安装 / Install"
			body += "\n\n应用位置 / Application\n" + s.target
		}
		if f.ID == "" {
			body += "\n\n请选择本机或外接磁盘，避免云同步目录。\nUse local or external storage outside cloud sync folders."
		}
		switch s.ask(setupTitle, body, action, change) {
		case 0:
			return false
		case 2:
			if parent := s.pick(selectParent); parent != "" {
				path = filepath.Join(parent, "HomeMemo Data")
			}
			continue
		}
		var stage string
		if s.target != "" {
			stage, err = s.stageInstall()
			if err != nil {
				msg := "安装失败。请检查可用空间和权限。 / Check available space and permissions."
				if errors.Is(err, os.ErrExist) {
					msg = "应用已存在，请从「应用程序」打开。 / Open the existing copy in Applications."
				}
				if s.ask(setupTitle, msg, retrySetup, "") == 0 {
					return false
				}
				continue
			}
		}
		if f.ID == "" {
			if filepath.Dir(path) == s.support {
				err = os.MkdirAll(s.support, 0700)
			}
			if err == nil {
				err = location.Save(settings, path, "")
			}
			if err != nil {
				if stage != "" {
					_ = os.RemoveAll(stage)
				}
				msg := "无法创建数据文件夹。请检查空间、权限或同名目录。 / Check free space, permissions and conflicting folder names."
				if s.ask(setupTitle, msg, retrySetup, "") == 0 {
					return false
				}
				continue
			}
		}
		if s.target == "" {
			return true
		}
		err = finishInstall(stage, s.target)
		if err != nil {
			if s.ask(setupTitle, "无法放置应用，请检查应用目录。 / Check the Applications folder.", retrySetup, "") == 0 {
				return false
			}
			continue
		}
		if err := exec.Command("/usr/bin/open", "-n", s.target).Run(); err != nil {
			s.ask(setupTitle, "安装已完成，请从「应用程序」打开。 / Installed. Open HomeMemo in Applications.", "好 / OK", "")
		}
		return false
	}
}

func (s macSetup) stageInstall() (string, error) {
	if _, err := os.Lstat(s.target); err == nil {
		return "", os.ErrExist
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	parent := filepath.Dir(s.target)
	if err := os.MkdirAll(parent, 0755); err != nil {
		return "", err
	}
	stage, err := os.MkdirTemp(parent, ".homememo-")
	if err != nil {
		return "", err
	}

	copyPath := filepath.Join(stage, "HomeMemo.app")
	if err := exec.Command("/usr/bin/ditto", s.source, copyPath).Run(); err != nil {
		_ = os.RemoveAll(stage)
		return "", err
	}
	if err := exec.Command("/usr/bin/codesign", "--verify", "--strict", copyPath).Run(); err != nil {
		_ = os.RemoveAll(stage)
		return "", err
	}
	return stage, nil
}

func finishInstall(stage, target string) error {
	defer os.RemoveAll(stage)
	copyPath := filepath.Join(stage, "HomeMemo.app")
	src, dst := C.CString(copyPath), C.CString(target)
	defer C.free(unsafe.Pointer(src))
	defer C.free(unsafe.Pointer(dst))
	if rc, err := C.installExclusive(src, dst); rc != 0 {
		return err
	}
	return nil
}

func settingsWindow(_ context.Context, path string, english bool) (string, error) {
	name := C.CString(path)
	defer C.free(unsafe.Pointer(name))
	var language C.int
	if english {
		language = 1
	}
	chosen := C.storagePanel(name, language)
	if chosen == nil {
		return "", nil
	}
	defer C.free(unsafe.Pointer(chosen))
	return C.GoString(chosen), nil
}

// Preferences 只传递显示状态。Data actions still require a separate authenticated request.
func (a *Access) Preferences(english, dark, admin, linked, blocked bool) map[string]bool {
	if !a.preferencesOpen.CompareAndSwap(false, true) {
		return nil
	}
	defer a.preferencesOpen.Store(false)
	if a.moving.Load() {
		return nil
	}
	var flags C.int
	for bit, on := range []bool{english, dark, admin, linked, blocked} {
		if on {
			flags |= 1 << bit
		}
	}
	result := int(C.preferencesPanel(flags))
	return map[string]bool{"english": result&1 != 0, "dark": result&2 != 0, "profile": result>>2 == 1, "storage": result>>2 == 2}
}
