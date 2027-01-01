//go:build darwin || linux

// 磁盘可用空间检查。Available disk space checks.

package photo

import (
	"golang.org/x/sys/unix"
	"os"
	"syscall"
)

func space(path string, size uint64) error {
	var stat unix.Statfs_t
	if err := unix.Statfs(path, &stat); err != nil {
		return err
	}
	if uint64(stat.Bavail)*uint64(stat.Bsize) < size+(1<<20) {
		return syscall.ENOSPC
	}
	return nil
}
func diskFull(error) bool { return false }
func syncDirectory(root *os.Root) error {
	dir, err := root.Open(".")
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}
