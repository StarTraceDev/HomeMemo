//go:build !production

// 内嵌界面资源。Embedded interface assets.

package main

import (
	"io/fs"
	"os"
)

// 开发服务器只能读取构建目录内的文件。
func assets() (fs.FS, func(), error) {
	root, err := os.OpenRoot("web/dist")
	if err != nil {
		return nil, nil, err
	}
	return root.FS(), func() { root.Close() }, nil
}
