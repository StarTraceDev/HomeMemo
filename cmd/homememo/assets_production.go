//go:build production

// 生产环境静态资源。Production assets.

package main

import (
	"io/fs"

	"github.com/StarTraceDev/HomeMemo/web"
)

func assets() (fs.FS, func(), error) {
	files, err := web.Assets()
	return files, func() {}, err
}
