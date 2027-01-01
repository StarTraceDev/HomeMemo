// 本地存储卷识别。Local filesystem detection.

package database

import "golang.org/x/sys/unix"

func localVolume(path string) error {
	var stat unix.Statfs_t
	if err := unix.Statfs(path, &stat); err != nil {
		return err
	}
	if stat.Flags&unix.MNT_LOCAL == 0 {
		return ErrRemote
	}
	return nil
}
