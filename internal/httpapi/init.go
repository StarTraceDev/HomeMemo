// 首次创建独立档案。Explicit archive initialization.

package httpapi

import (
	"bufio"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"

	"github.com/StarTraceDev/HomeMemo/internal/auth"
	"github.com/StarTraceDev/HomeMemo/internal/location"
)

// Initialize creates a new archive explicitly. 初始化只接受显式指定的新位置。日常启动绝不创建替代档案。
func Initialize(settings, path string, input io.Reader) error {
	if !filepath.IsAbs(settings) || !filepath.IsAbs(path) || filepath.Clean(path) != path || filepath.Clean(settings) != settings || settings == path {
		return os.ErrInvalid
	}
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		return os.ErrExist
	}
	sc := bufio.NewScanner(input)
	if !sc.Scan() {
		return auth.ErrPassword
	}
	password := sc.Text()
	if !sc.Scan() {
		return auth.ErrMismatch
	}
	repeat := sc.Text()
	if err := auth.ValidatePassword(password, repeat); err != nil {
		return err
	}
	if err := location.Save(settings, path, ""); err != nil {
		return err
	}
	db, err := OpenArchive(settings)
	if err != nil {
		return err
	}
	_, err = auth.New(db).Create(context.Background(), password, repeat)
	return errors.Join(err, db.Close())
}
