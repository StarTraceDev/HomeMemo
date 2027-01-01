//go:build production && !darwin && (!windows || wv2runtime.error)

// 桌面安装与系统目录对话框。Windows and Linux setup and native folder dialogs.

package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	goruntime "runtime"
	"sync"

	"github.com/StarTraceDev/HomeMemo/internal/database"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

func runDesktop(app *options.App) error {
	// 系统选择器需要已初始化的原生窗口。在取得独占权之前保持窗口隐藏。
	app.StartHidden = true
	access := &Access{}
	bindDesktop(app, access)
	var once sync.Once
	var db *database.DB
	app.OnDomReady = func(ctx context.Context) {
		once.Do(func() {
			ui := folderUI{
				ask: func(message string) bool {
					answer, err := runtime.MessageDialog(ctx, runtime.MessageDialogOptions{
						Type: runtime.QuestionDialog, Title: "HomeMemo", Message: message, DefaultButton: "No",
					})
					return err == nil && answer == "Yes"
				},
				pick: func(title string) (string, error) {
					return runtime.OpenDirectoryDialog(ctx, runtime.OpenDialogOptions{Title: title})
				},
			}
			for {
				config, err := os.UserConfigDir()
				// Windows 的 Roaming 配置可能跨设备同步，磁盘位置仅保留在本机。
				if goruntime.GOOS == "windows" {
					config, err = os.UserCacheDir()
				}
				if err == nil {
					writer := ui.open(filepath.Join(config, "HomeMemo"))
					if writer == nil {
						break
					}
					db, err = openDatabase(ctx, writer)
					if err == nil || !ui.ask(databaseMessage(err)) {
						break
					}
					continue
				}
				if !ui.ask(settingsFailed) {
					break
				}
			}
			if db == nil {
				runtime.Quit(ctx)
				return
			}
			access.attach(db)
			runtime.WindowShow(ctx)
		})
	}
	err := wails.Run(app)
	// 与异步的首次 DomReady 同步，关闭时不能再启动一次目录选择。
	once.Do(func() {})
	if db != nil {
		access.detach()
		return errors.Join(err, db.Close())
	}
	return err
}

// Windows 和 Linux 由系统提供独立的设置、目录选择和二次确认窗口。
func settingsWindow(ctx context.Context, path string, english bool) (string, error) {
	title, body, prompt, confirm := "设置 · 存储位置", "当前数据文件夹\n"+path+"\n\n要更改存储位置吗？", "选择新位置的上级文件夹", "复制到以下新目录并切换？\n原目录会保留。请使用本机或直连磁盘，避免云同步目录。若上次复制中断，新目录将带唯一后缀。完成后需重新登录。\n\n"
	if english {
		title, body, prompt, confirm = "Settings · Storage", "Current data folder\n"+path+"\n\nChange the storage location?", "Choose a new parent folder", "Copy to this new folder and switch?\nThe old folder will be kept. Use a local or attached drive outside cloud sync. After an interruption a unique suffix is added. Sign in again after the switch.\n\n"
	}
	ask := func(message string) (bool, error) {
		answer, err := runtime.MessageDialog(ctx, runtime.MessageDialogOptions{Type: runtime.QuestionDialog, Title: title, Message: message, DefaultButton: "No"})
		return answer == "Yes", err
	}
	if ok, err := ask(body); err != nil || !ok {
		return "", err
	}
	parent, err := runtime.OpenDirectoryDialog(ctx, runtime.OpenDialogOptions{Title: prompt, CanCreateDirectories: true})
	if err != nil || parent == "" {
		return "", err
	}
	if ok, err := ask(confirm + filepath.Join(parent, "HomeMemo Data")); err != nil || !ok {
		return "", err
	}
	return parent, nil
}
