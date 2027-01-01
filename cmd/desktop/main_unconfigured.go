//go:build !production || (windows && !wv2runtime.error)

// 桌面构建条件提示。Desktop build prerequisite diagnostics.

package main

import "log"

// Wails 默认的 Windows 缺件处理会提示下载。桌面版必须显式使用离线错误策略。
func main() {
	log.Fatal("请先在 web 目录执行 npm run build，再从仓库根目录执行 go run -tags sqlite_fts5,production,wv2runtime.error,webkit2_41 ./cmd/desktop")
}
