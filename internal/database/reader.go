// 档案外部目标路径校验。Destination path checks outside the archive.

package database

import (
	"errors"
	"os"
	"path/filepath"
)

// ErrArchiveTarget 表示阅读包目标位于受管理的档案内。
var ErrArchiveTarget = errors.New("reading destination inside archive")

// ReadingDestination 解析本机目录别名，阻止导出至档案及其子目录。
func (d *DB) ReadingDestination(dest string) (string, error) {
	folder, err := d.writer.Folder()
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(dest) {
		return "", ErrArchiveTarget
	}
	target, err := filepath.EvalSymlinks(dest)
	if err != nil {
		return "", err
	}
	archive, err := os.Stat(folder.Path)
	if err != nil {
		return "", err
	}
	for path := target; ; path = filepath.Dir(path) {
		info, err := os.Stat(path)
		if err != nil {
			return "", err
		}
		if !info.IsDir() || os.SameFile(archive, info) {
			return "", ErrArchiveTarget
		}
		if path == filepath.Dir(path) {
			break
		}
	}
	return target, nil
}
