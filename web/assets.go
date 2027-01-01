//go:build production

// 内嵌界面资源。Embedded interface assets.

// Package web 提供桌面程序内嵌的启动页。
package web

import (
	"embed"
	"io/fs"
)

// 仅嵌入构建产物，避免打包源码、开发配置或无关文件。
//
//go:embed dist/index.html dist/homememo.svg dist/assets/*.js dist/assets/*.css
var bundle embed.FS

// Assets 返回以构建目录为根的只读文件系统。
func Assets() (fs.FS, error) {
	return fs.Sub(bundle, "dist")
}
