//go:build production

// 档案目录选择与重连。Folder selection and reconnection.

package main

import (
	"errors"
	"path/filepath"

	"github.com/StarTraceDev/HomeMemo/internal/location"
)

const (
	busyFolder     = "另一个家忆空间正在使用此数据文件夹。请先关闭它，再重试。\nThis folder is open in another HomeMemo window. Close it and retry."
	lockFailed     = "无法锁定数据文件夹。请检查写权限和磁盘状态后重试。\nCannot lock this folder. Check write access and the disk, then retry."
	missingFolder  = "原数据文件夹不可用。要重新定位原文件夹吗？\nThe data folder is unavailable. Locate the original folder?"
	confirmFolder  = "在所选位置新建 HomeMemo Data 文件夹吗？\nCreate a HomeMemo Data folder in the selected location?"
	pickParent     = "选择本机或外接磁盘上的位置 / Choose a local or external drive folder"
	pickOriginal   = "选择原数据文件夹 / Select the original HomeMemo data folder"
	saveFailed     = "无法保存位置。请检查文件夹、目录标识和权限后重试。\nCheck the folder, its identity and permissions, then retry."
	settingsFailed = "无法读取位置设置。请检查文件及权限后重试。\nCheck the location settings and permissions, then retry."
)

type folderUI struct {
	ask  func(string) bool
	pick func(string) (string, error)
}

func lockMessage(err error) string {
	if errors.Is(err, location.ErrBusy) {
		return busyFolder
	}
	return lockFailed
}

func (ui folderUI) open(settings string) *location.Writer {
	for {
		f, err := location.Load(settings)
		switch {
		case err == nil && f.ID != "":
			writer, err := location.Acquire(settings)
			if err == nil {
				return writer
			}
			if !ui.ask(lockMessage(err)) {
				return nil
			}
			continue
		case err != nil && f.ID == "":
			if !ui.ask(settingsFailed) {
				return nil
			}
			continue
		}
		prompt := pickParent
		if f.ID != "" {
			if !ui.ask(missingFolder) {
				return nil
			}
			prompt = pickOriginal
		}
		path, err := ui.pick(prompt)
		if err != nil {
			if !ui.ask(saveFailed) {
				return nil
			}
			continue
		}
		if path == "" {
			return nil
		}
		if f.ID == "" {
			if !ui.ask(confirmFolder) {
				return nil
			}
			path = filepath.Join(path, "HomeMemo Data")
		}
		if err := location.Save(settings, path, f.ID); err != nil {
			msg := saveFailed
			if errors.Is(err, location.ErrBusy) {
				msg = busyFolder
			}
			if !ui.ask(msg) {
				return nil
			}
		}
	}
}
