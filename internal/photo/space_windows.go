// 磁盘可用空间检查。Available disk space checks.

package photo

import (
	"errors"
	"golang.org/x/sys/windows"
	"os"
	"syscall"
)

func space(path string, size uint64) error {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	var free uint64
	if err := windows.GetDiskFreeSpaceEx(p, &free, nil, nil); err != nil {
		return err
	}
	if free < size+(1<<20) {
		return syscall.ENOSPC
	}
	return nil
}
func diskFull(err error) bool { return errors.Is(err, windows.ERROR_DISK_FULL) }

// Windows 不支持通过普通目录句柄 FlushFileBuffers，数据文件已在发布前同步。
func syncDirectory(*os.Root) error { return nil }
