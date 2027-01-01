// 单实例写锁与目录身份核对。Single-writer locks and directory identity checks.

package location

import (
	"crypto/rand"
	"errors"
	"io"
	"os"
	"sync"
)

// ErrBusy means another writer already holds this data directory.
var ErrBusy = errors.New("data folder is in use")

// ErrUnconfigured means no data folder has been chosen yet.
var ErrUnconfigured = errors.New("data folder is not configured")

// Writer holds the operating system lock until Close or process exit.
type Writer struct {
	settings string
	folder   Folder
	file     *os.File
	once     sync.Once
	err      error
}

// Folder verifies that the current path still refers to the locked folder.
func (w *Writer) Folder() (Folder, error) {
	if w == nil || w.file == nil {
		return Folder{}, os.ErrInvalid
	}
	root, err := openFolder(w.folder)
	if err != nil {
		return Folder{}, err
	}
	defer root.Close()
	if err := checkIdentity(root, w.file, w.folder.ID); err != nil {
		return Folder{}, err
	}
	return w.folder, nil
}

// Close releases the writer exactly once, including on startup failure.
func (w *Writer) Close() error {
	if w == nil || w.file == nil {
		return os.ErrInvalid
	}
	w.once.Do(func() { w.err = errors.Join(unlock(w.file), w.file.Close()) })
	return w.err
}

// Acquire checks the saved identity and obtains exclusive access without waiting.
// Missing paths and unsupported file locking never fall back to an unlocked writer.
func Acquire(settings string) (*Writer, error) {
	f, err := readSettings(settings)
	if err != nil {
		return nil, err
	}
	if f.ID == "" {
		return nil, ErrUnconfigured
	}
	w, err := acquireFolder(f)
	if err == nil {
		w.settings = settings
		clearPending(f)
	}
	return w, err
}

func acquireFolder(f Folder) (*Writer, error) {
	root, err := openFolder(f)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	// 使用已有标识文件作为锁对象，不按路径或 PID 判断占用，也不删除锁文件。
	// 相同目录的不同入口会锁住同一文件；进程异常退出时由系统回收锁。
	file, err := root.OpenFile(marker, os.O_RDWR, 0)
	if err != nil {
		return nil, err
	}
	if err := tryLock(file); err != nil {
		return nil, errors.Join(err, file.Close())
	}
	w := &Writer{file: file, folder: f}
	if err := checkIdentity(root, file, f.ID); err != nil {
		return nil, errors.Join(err, w.Close())
	}
	// 写探针也必须在取得独占锁之后，第二个进程只读取目录。
	probe := ".write-" + rand.Text()
	tmp, err := root.OpenFile(probe, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return nil, errors.Join(err, w.Close())
	}
	if err := errors.Join(tmp.Close(), root.Remove(probe)); err != nil {
		return nil, errors.Join(err, w.Close())
	}
	return w, nil
}

func openFolder(f Folder) (*os.Root, error) {
	info, err := os.Lstat(f.Path)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, os.ErrInvalid
	}
	root, err := os.OpenRoot(f.Path)
	if err != nil {
		return nil, err
	}
	current, err := root.Stat(".")
	if err != nil || !os.SameFile(info, current) {
		return nil, errors.Join(os.ErrInvalid, err, root.Close())
	}
	entry, err := root.Lstat(marker)
	if err != nil || !entry.Mode().IsRegular() || entry.Size() != 32 {
		return nil, errors.Join(os.ErrInvalid, err, root.Close())
	}
	return root, nil
}

func checkIdentity(root *os.Root, file *os.File, id string) error {
	entry, err := root.Lstat(marker)
	if err != nil {
		return err
	}
	locked, err := file.Stat()
	if err != nil {
		return err
	}
	if !entry.Mode().IsRegular() || !os.SameFile(entry, locked) {
		return os.ErrInvalid
	}
	raw, err := io.ReadAll(io.NewSectionReader(file, 0, 33))
	if err != nil {
		return err
	}
	if string(raw) != id {
		return os.ErrInvalid
	}
	return nil
}
