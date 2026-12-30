//go:build production && !darwin && (!windows || wv2runtime.error)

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
	app.Bind = []interface{}{access}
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
