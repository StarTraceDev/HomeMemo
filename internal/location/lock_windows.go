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
