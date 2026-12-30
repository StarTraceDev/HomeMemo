//go:build production && (!windows || wv2runtime.error)

package main

import (
	"fmt"
	"log"

	"github.com/StarTraceDev/HomeMemo/web"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
)

func run() error {
	assets, err := web.Assets()
	if err != nil {
		return fmt.Errorf("打开内嵌资源失败: %w", err)
	}
	if err := validateAssets(assets); err != nil {
		return fmt.Errorf("启动页资源不完整，请重新构建应用: %w", err)
	}

	// 只从内嵌文件加载界面。没有开发服务器、网络监听或本地业务绑定。
	return wails.Run(&options.App{
		Title: "HomeMemo",
		Width: 1152, Height: 720,
		MinWidth: 420, MinHeight: 360,
		AssetServer: &assetserver.Options{Assets: assets, Middleware: localOnly},
	})
}

func main() {
	if !prepareDesktop() {
		return
	}
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
