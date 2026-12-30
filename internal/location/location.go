// Package location records the data folder chosen during local setup.
package location

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
)

const marker = ".homememo-id"

// Folder identifies a data directory even after a removable volume moves.
type Folder struct {
	Path string `json:"path"`
	ID   string `json:"id"`
}

func readSettings(settings string) (Folder, error) {
	var f Folder
	path := filepath.Join(settings, "location.json")
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return f, nil
	}
	if err != nil {
		return f, err
	}
	if !info.Mode().IsRegular() || info.Size() > 16384 {
		return f, os.ErrInvalid
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return f, err
	}
	if json.Unmarshal(raw, &f) != nil || !filepath.IsAbs(f.Path) || filepath.Clean(f.Path) != f.Path || len(f.ID) != 32 {
		return Folder{}, os.ErrInvalid
	}
	if _, err := hex.DecodeString(f.ID); err != nil {
		return Folder{}, os.ErrInvalid
	}
	return f, nil
}

// Load returns an empty folder on first use. If the disk is missing, callers
// receive the saved identity and an error so they can request the original.
func Load(settings string) (Folder, error) {
	f, err := readSettings(settings)
	if err != nil || f.ID == "" {
		return f, err
	}
	return f, verify(f)
}

func verify(f Folder) error {
	info, err := os.Lstat(f.Path)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return os.ErrInvalid
	}
	root, err := os.OpenRoot(f.Path)
	if err != nil {
		return err
	}
	defer root.Close()
	info, err = root.Lstat(marker)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() != 32 {
		return os.ErrInvalid
	}
	id, err := root.ReadFile(marker)
	if err != nil {
		return err
	}
	if string(id) != f.ID {
		return os.ErrInvalid
	}
	// 只有标识相符后才探测写权限。不得在同名空目录里初始化新档案。
	probe := ".write-" + rand.Text()
	file, err := root.OpenFile(probe, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	return errors.Join(file.Close(), root.Remove(probe))
}

// Save records a new private directory or reconnects the exact original.
// An empty expectedID is only valid for the first installation.
func Save(settings, path, expectedID string) (result error) {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return os.ErrInvalid
	}
	old, err := readSettings(settings)
	if err != nil {
		return err
	}
	if old.ID != expectedID {
		return os.ErrExist
	}
	f := Folder{Path: path, ID: expectedID}
	if expectedID == "" {
		var id [16]byte
		if _, err := rand.Read(id[:]); err != nil {
			return err
		}
		f.ID = hex.EncodeToString(id[:])
		// 只创建最后一级，外接盘被拔出时不能在原挂载位置补建父目录。
		if err := os.Mkdir(path, 0700); err != nil {
			return err
		}
		m, err := os.OpenFile(filepath.Join(path, marker), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			_ = os.Remove(path)
			return err
		}
		identity, _ := m.Stat()
		// 回滚仅清理本次创建的标识和空文件夹，不递归删除用户文件。
		defer func() {
			if result != nil {
				name := filepath.Join(path, marker)
				if original, err := os.Lstat(name); err == nil && identity != nil && os.SameFile(original, identity) {
					_ = os.Remove(name)
					_ = os.Remove(path)
				}
			}
		}()
		_, err = io.WriteString(m, f.ID)
		if err = errors.Join(err, m.Close()); err != nil {
			return err
		}
	}
	if err := verify(f); err != nil {
		return err
	}
	if err := os.MkdirAll(settings, 0700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(settings, ".location-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	err = json.NewEncoder(tmp).Encode(f)
	if err = errors.Join(err, tmp.Sync(), tmp.Close()); err != nil {
		return err
	}
	dest := filepath.Join(settings, "location.json")
	if expectedID == "" {
		// 并发运行的两个首次安装程序不能覆盖对方刚刚选好的路径。
		return os.Link(tmp.Name(), dest)
	}
	return os.Rename(tmp.Name(), dest)
}
