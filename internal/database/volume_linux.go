// 本地存储卷识别。Local filesystem detection.

package database

import "golang.org/x/sys/unix"

func localVolume(path string) error {
	var stat unix.Statfs_t
	if err := unix.Statfs(path, &stat); err != nil {
		return err
	}
	switch uint32(stat.Type) {
	case unix.CIFS_SUPER_MAGIC, unix.SMB2_SUPER_MAGIC, unix.NFS_SUPER_MAGIC:
		return ErrRemote
	}
	return nil
}
