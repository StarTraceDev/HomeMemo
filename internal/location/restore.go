// 新目录暂存与原子切换。Folder staging and atomic activation.

package location

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

// Restoration 保存恢复专用新目录的文件身份。仅允许切换到同一目录。
type Restoration struct {
	folder Folder
	info   os.FileInfo
	active bool
}

// PrepareRestore 只能在原目录旁创建全新目录，不复用已有路径。
func (w *Writer) PrepareRestore(id string) (*Restoration, error) {
	if _, err := hex.DecodeString(id); err != nil || len(id) != 32 || w.settings == "" {
		return nil, os.ErrInvalid
	}
	current, err := w.Folder()
	if err != nil {
		return nil, err
	}
	return prepareTarget(filepath.Join(filepath.Dir(current.Path), "HomeMemo Restored"), id)
}

// PrepareCopy 为当前档案创建独占的新目录，不接管已存在的文件夹。
func (w *Writer) PrepareCopy(parent string) (*Restoration, error) {
	current, err := w.Folder()
	if err != nil {
		return nil, err
	}
	if !filepath.IsAbs(parent) || w.settings == "" {
		return nil, os.ErrInvalid
	}
	path := filepath.Join(parent, "HomeMemo Data")
	target, err := prepareTarget(path, current.ID)
	if errors.Is(err, os.ErrExist) && interrupted(path, current.ID) {
		// 不接管残缺副本，也不删除任何文件。Retry in a fresh sibling, leaving partial data untouched.
		return prepareTarget(path+"-"+rand.Text(), current.ID)
	}
	return target, err
}

const pending = ".homememo-incomplete"

func interrupted(path, id string) bool {
	root, err := openFolder(Folder{Path: path, ID: id})
	if err != nil {
		return false
	}
	defer root.Close()
	info, err := root.Lstat(pending)
	if err != nil || !info.Mode().IsRegular() || info.Size() != 32 {
		return false
	}
	data, err := root.ReadFile(pending)
	if err != nil || string(data) != id {
		return false
	}
	data, err = root.ReadFile(marker)
	return err == nil && string(data) == id
}

func prepareTarget(path, id string) (*Restoration, error) {
	if err := os.Mkdir(path, 0700); err != nil {
		return nil, err
	}
	info, err := os.Lstat(path)
	if err != nil || !info.IsDir() {
		return nil, os.ErrInvalid
	}
	r := &Restoration{folder: Folder{Path: path, ID: id}, info: info}
	// 先落盘未完成标志，防止断电后把半份档案当作原件重新连接。
	// Persist the incomplete flag before making the archive identity visible.
	for _, name := range []string{pending, marker} {
		file, err := os.OpenFile(filepath.Join(path, name), os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
		if err != nil {
			return nil, errors.Join(err, r.Close())
		}
		_, err = file.WriteString(id)
		if err := errors.Join(err, file.Sync(), file.Close()); err != nil {
			return nil, errors.Join(err, r.Close())
		}
	}
	if err := syncDir(path); err != nil {
		return nil, errors.Join(err, r.Close())
	}
	return r, nil
}

func (r *Restoration) unchanged() bool {
	info, err := os.Lstat(r.folder.Path)
	return err == nil && os.SameFile(info, r.info)
}

// Close 在尚未切换时仅清除本次新建且未被替换的目录。
func (r *Restoration) Close() error {
	if r.active {
		return nil
	}
	if !r.unchanged() {
		return os.ErrInvalid
	}
	return os.RemoveAll(r.folder.Path)
}

// Acquire 获取恢复目录独占权，不修改位置设置。
func (r *Restoration) Acquire() (*Writer, error) {
	if !r.unchanged() {
		return nil, os.ErrInvalid
	}
	return acquireFolder(r.folder)
}

// Activate 在原目录和恢复目录均持锁且身份有效时原子切换位置。
func (r *Restoration) Activate(old, next *Writer) error {
	current, err := old.Folder()
	if err != nil {
		return err
	}
	target, err := next.Folder()
	if err != nil || target != r.folder || !r.unchanged() {
		return os.ErrInvalid
	}
	saved, err := readSettings(old.settings)
	if err != nil || saved != current {
		return os.ErrInvalid
	}
	tmp, err := os.CreateTemp(old.settings, ".restore-location-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := errors.Join(json.NewEncoder(tmp).Encode(target), tmp.Sync(), tmp.Close()); err != nil {
		return err
	}
	for _, path := range []string{filepath.Join(target.Path, "database"), filepath.Join(target.Path, "originals"), target.Path, filepath.Dir(target.Path)} {
		if err := syncDir(path); err != nil {
			return err
		}
	}
	if err := publishLocation(tmp.Name(), filepath.Join(old.settings, "location.json")); err != nil {
		return err
	}
	next.settings = old.settings
	r.active = true
	// 配置已切换，不能再回滚删除目标。Never delete the live copy after the commit point.
	if syncDir(old.settings) == nil {
		clearPending(target)
	}
	return nil
}

// 已提交的配置是唯一依据。A crash after publication can leave a harmless pending marker.
func clearPending(f Folder) {
	if interrupted(f.Path, f.ID) {
		if os.Remove(filepath.Join(f.Path, pending)) == nil {
			_ = syncDir(f.Path)
		}
	}
}
