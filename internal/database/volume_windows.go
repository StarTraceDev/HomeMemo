// 本地存储卷识别。Local filesystem detection.

package database

import (
	"golang.org/x/sys/windows"
	"path/filepath"
	"strings"
)

func localVolume(path string) error {
	volume := filepath.VolumeName(path)
	if strings.HasPrefix(volume, `\\`) {
		return ErrRemote
	}
	root, err := windows.UTF16PtrFromString(volume + `\`)
	if err != nil {
		return err
	}
	switch windows.GetDriveType(root) {
	case windows.DRIVE_FIXED, windows.DRIVE_REMOVABLE, windows.DRIVE_RAMDISK:
		return nil
	}
	return ErrRemote
}
