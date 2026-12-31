//go:build production

package main

import (
	"io/fs"

	"github.com/StarTraceDev/HomeMemo/web"
)

func assets() (fs.FS, func(), error) {
	files, err := web.Assets()
	return files, func() {}, err
}
