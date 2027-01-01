// 文件区间锁与写穿透。Windows byte-range locks and write-through.

package location

import (
	"errors"
	"os"

	"golang.org/x/sys/windows"
)

// Windows 的字节范围锁会阻止重叠读取。锁定标识内容以外的一字节，
// 保留目录核对能力，不修改标识文件，也不依赖新增的锁文件。
const lockOffset = 4096

func tryLock(file *os.File) error {
	flags := uint32(windows.LOCKFILE_EXCLUSIVE_LOCK | windows.LOCKFILE_FAIL_IMMEDIATELY)
	err := windows.LockFileEx(windows.Handle(file.Fd()), flags, 0, 1, 0, &windows.Overlapped{Offset: lockOffset})
	if errors.Is(err, windows.ERROR_LOCK_VIOLATION) {
		return ErrBusy
	}
	return err
}

func unlock(file *os.File) error {
	return windows.UnlockFileEx(windows.Handle(file.Fd()), 0, 1, 0, &windows.Overlapped{Offset: lockOffset})
}

// Windows 使用写穿透替换配置。Request write-through when replacing the settings file on Windows.
func publishLocation(from, to string) error {
	src, err := windows.UTF16PtrFromString(from)
	if err != nil {
		return err
	}
	dst, err := windows.UTF16PtrFromString(to)
	if err != nil {
		return err
	}
	return windows.MoveFileEx(src, dst, windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH)
}

// Windows 不支持普通目录句柄的文件同步。Windows directory handles do not support file Sync.
func syncDir(string) error { return nil }
