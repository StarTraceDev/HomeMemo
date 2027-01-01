// SQLite档案打开与完整性检查。SQLite archive startup and integrity checks.

// Package database manages the single SQLite database of a locked local archive.
package database

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"sync"

	"github.com/StarTraceDev/HomeMemo/internal/location"
	"github.com/StarTraceDev/HomeMemo/migrations"
)

const filename = "homememo.sqlite"

// ErrNewer indicates a schema that requires a newer application.
var ErrNewer = errors.New("newer archive schema")

// ErrInvalid indicates missing, mismatched or inconsistent archive data.
var ErrInvalid = errors.New("invalid archive database")

// ErrRemote is returned for detected network volumes where WAL is unsafe.
var ErrRemote = errors.New("network data folder unsupported")

// DB owns the SQLite pool and its directory lock as a single desktop session.
type DB struct {
	sql      *sql.DB
	writer   *location.Writer
	exchange sync.Mutex
	previews sync.RWMutex
	jobs     videoJobs
	once     sync.Once
	err      error
}

// Close closes SQLite before releasing exclusive ownership of the folder.
func (d *DB) Close() error {
	d.once.Do(func() {
		// 先终止并等待后台转码队列退出，再关闭数据库和目录锁。
		d.stopVideoJobs()
		d.err = errors.Join(d.sql.Close(), d.writer.Close())
	})
	return d.err
}

// Open takes ownership of writer, including on failure. Callers must not
// close or reuse writer after passing it to Open.
func Open(ctx context.Context, writer *location.Writer) (*DB, error) {
	return open(ctx, writer, migrations.SQL())
}

func open(ctx context.Context, w *location.Writer, scripts []string) (result *DB, err error) {
	if w == nil {
		return nil, os.ErrInvalid
	}
	defer func() {
		if result == nil {
			err = errors.Join(err, w.Close())
		}
	}()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	folder, err := w.Folder()
	if err != nil {
		return nil, err
	}
	if err := localVolume(folder.Path); err != nil {
		return nil, err
	}
	dir := filepath.Join(folder.Path, "database")
	// 数据库与目录标识分别保存。已初始化的卷即使整个 database 子目录丢失，
	// 也只能提示恢复，不能把它当作第一次使用的空目录。
	initialized := filepath.Join(folder.Path, ".homememo-db")
	state, stateErr := os.Lstat(initialized)
	if stateErr != nil && !os.IsNotExist(stateErr) {
		return nil, stateErr
	}
	if stateErr == nil && !state.Mode().IsRegular() {
		return nil, ErrInvalid
	}
	info, err := os.Lstat(dir)
	if errors.Is(err, os.ErrNotExist) {
		if stateErr == nil {
			return nil, ErrInvalid
		}
		if err := initialize(ctx, folder, dir, scripts); err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	} else if !info.IsDir() {
		return nil, ErrInvalid
	}
	if err := localVolume(dir); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, filename)
	// 已有目录绝不以 create 模式打开，防止文件丢失后静默新建空档案。
	for _, suffix := range []string{"", "-journal", "-wal", "-shm"} {
		entry, err := os.Lstat(path + suffix)
		if suffix != "" && errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, errors.Join(ErrInvalid, err)
		}
		if !entry.Mode().IsRegular() || (suffix == "" && entry.Size() == 0) {
			return nil, ErrInvalid
		}
	}
	db, err := connect(path)
	if err != nil {
		return nil, err
	}
	defer func() {
		if result == nil {
			err = errors.Join(err, db.Close())
		}
	}()
	current, err := validate(ctx, db, folder.ID, scripts)
	if err != nil {
		return nil, err
	}
	if current < len(scripts) {
		if err := snapshot(ctx, db, dir, current); err != nil {
			return nil, err
		}
		if err := apply(ctx, db, folder.ID, scripts, current); err != nil {
			return nil, err
		}
	}
	var journal string
	if err := db.QueryRowContext(ctx, "PRAGMA journal_mode=WAL").Scan(&journal); err != nil {
		return nil, err
	}
	if journal != "wal" {
		return nil, errors.New("WAL unavailable")
	}
	if os.IsNotExist(stateErr) {
		file, err := os.OpenFile(initialized, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return nil, err
		}
		if err := file.Close(); err != nil {
			return nil, err
		}
	}
	// 独占目录锁已取得，旧进程不再可能继续输出，清理中断时的临时引用。
	if len(scripts) >= 8 && scripts[7] == migrations.SQL()[7] {
		if _, err := db.ExecContext(ctx, "DELETE FROM snapshot_item"); err != nil {
			return nil, err
		}
	}
	if len(scripts) >= 16 {
		if err := rebuildSearch(ctx, db); err != nil {
			return nil, err
		}
	}
	// 恢复旧备份后视频任务表为空，按原件补齐排队任务，打开后即可重新生成预览。
	if len(scripts) >= 14 && scripts[13] == migrations.SQL()[13] {
		if err := ensureVideoJobs(ctx, db); err != nil {
			return nil, err
		}
	}
	return &DB{sql: db, writer: w}, nil
}

func connect(path string) (*sql.DB, error) {
	path = filepath.ToSlash(path)
	if runtime.GOOS == "windows" {
		path = "/" + path
	}
	uri := url.URL{Scheme: "file", Path: path, RawQuery: "mode=rw&_foreign_keys=on&_synchronous=FULL&_busy_timeout=3000&_txlock=immediate"}
	db, err := sql.Open("sqlite3", uri.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	return db, nil
}

func initialize(ctx context.Context, folder location.Folder, dir string, scripts []string) error {
	// 临时库与正式库位于相同卷。提交成功并关库后，整个目录一次就位。
	stage, err := os.MkdirTemp(folder.Path, ".database-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	path := filepath.Join(stage, filename)
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	db, err := connect(path)
	if err != nil {
		return err
	}
	if err := errors.Join(apply(ctx, db, folder.ID, scripts, 0), db.Close()); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return os.Rename(stage, dir)
}
