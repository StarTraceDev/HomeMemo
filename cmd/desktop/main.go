//go:build production && (!windows || wv2runtime.error)

// 应用启动与退出。Application startup and shutdown.

package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/StarTraceDev/HomeMemo/internal/photo"
	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/StarTraceDev/HomeMemo/web"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
)

func run() error {
	assets, err := web.Assets()
	if err != nil {
		return fmt.Errorf("打开内嵌资源失败: %w", err)
	}
	if err := validateAssets(assets); err != nil {
		return fmt.Errorf("启动页资源不完整，请重新构建应用: %w", err)
	}

	// 只从内嵌文件加载界面。只绑定授权入口，不开放网络监听。
	return runDesktop(&options.App{
		Title: "HomeMemo",
		Mac:   &mac.Options{TitleBar: mac.TitleBarHiddenInset(), DisableEscapeExitsFullscreen: true},
		Width: 1152, Height: 720,
		MinWidth: 420, MinHeight: 360,
		AssetServer: &assetserver.Options{Assets: assets, Middleware: localOnly},
	})
}

func bindDesktop(app *options.App, a *Access) {
	app.AssetServer.Middleware = assetserver.ChainMiddleware(localOnly, a.media)
	app.Bind = []interface{}{a}
	app.OnBeforeClose = func(context.Context) bool { return a.moving.Load() }
	app.OnStartup = func(ctx context.Context) {
		a.mu.Lock()
		defer a.mu.Unlock()
		a.settings = func(path string, english bool) (string, error) { return settingsWindow(ctx, path, english) }
		a.pickRestore = func() (string, string, error) {
			folder, err := runtime.OpenDirectoryDialog(ctx, runtime.OpenDialogOptions{Title: "选择包含 archive.tar.age 的备份文件夹 / Select the folder containing archive.tar.age"})
			if err != nil || folder == "" {
				return "", "", err
			}
			key, err := runtime.OpenFileDialog(ctx, runtime.OpenDialogOptions{Title: "选择密钥 key.age / Select key.age", Filters: []runtime.FileFilter{{DisplayName: "age", Pattern: "*.age"}}})
			return folder, key, err
		}
		a.pickKey = func() (string, error) {
			return runtime.OpenDirectoryDialog(ctx, runtime.OpenDialogOptions{Title: "单独存放密钥 / Save the key separately", CanCreateDirectories: true})
		}
		a.pickBackup = func() (string, error) {
			return runtime.OpenDirectoryDialog(ctx, runtime.OpenDialogOptions{Title: "选择加密归档存放位置 / Choose a backup folder", CanCreateDirectories: true})
		}
		a.pickReader = func() (string, error) {
			return runtime.OpenDirectoryDialog(ctx, runtime.OpenDialogOptions{Title: "选择阅读包存放位置 / Choose a reading folder", CanCreateDirectories: true})
		}
		a.pickRecording = func() (string, error) {
			return runtime.OpenFileDialog(ctx, runtime.OpenDialogOptions{
				Title: "选择录音 / Choose recording", Filters: []runtime.FileFilter{{DisplayName: "WAV / MP3 / M4A", Pattern: "*.wav;*.mp3;*.m4a;*.WAV;*.MP3;*.M4A"}}})
		}
		a.pickVideo = func() (string, error) {
			return runtime.OpenFileDialog(ctx, runtime.OpenDialogOptions{
				Title: "选择视频 / Choose a video", Filters: []runtime.FileFilter{{DisplayName: "MP4 / MOV / M4V / MKV / WebM / AVI", Pattern: "*.mp4;*.mov;*.m4v;*.mkv;*.webm;*.avi;*.MP4;*.MOV;*.M4V;*.MKV;*.WEBM;*.AVI"}}})
		}
		a.pickPhoto = func() (string, error) {
			return runtime.OpenFileDialog(ctx, runtime.OpenDialogOptions{
				Title: "选择照片 / Choose a photo", Filters: []runtime.FileFilter{{DisplayName: "JPEG / PNG", Pattern: "*.jpg;*.jpeg;*.png;*.JPG;*.JPEG;*.PNG"}},
			})
		}
	}
}

func main() {
	if photo.ProbeMode() {
		os.Exit(photo.Probe())
	}
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
