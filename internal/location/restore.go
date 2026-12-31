package location

import (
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
	return prepareTarget(filepath.Join(parent, "HomeMemo Data"), current.ID)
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
	file, err := os.OpenFile(filepath.Join(path, marker), os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
	if err != nil {
		return nil, errors.Join(err, r.Close())
	}
	_, err = file.WriteString(id)
	if err := errors.Join(err, file.Sync(), file.Close()); err != nil {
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
	if err := os.Rename(tmp.Name(), filepath.Join(old.settings, "location.json")); err != nil {
		return err
	}
	next.settings = old.settings
	r.active = true
	return nil
}
