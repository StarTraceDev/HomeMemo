// 备份恢复与目录切换。Backup restoration and folder activation.

package database

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"io"
	"os"
	"path/filepath"

	"github.com/StarTraceDev/HomeMemo/internal/backup"
	"github.com/StarTraceDev/HomeMemo/internal/location"
	"github.com/StarTraceDev/HomeMemo/internal/photo"
)

// ErrOccupied 表示当前实例已有档案内容或目标路径已存在。
var ErrOccupied = errors.New("restore requires a new instance")

// Empty 检查所有业务表，防止未创建管理员但已有人物的档案被切换。
func (d *DB) Empty(ctx context.Context) error {
	for _, e := range entities {
		if e.table == "archive" {
			continue
		}
		var found bool
		if err := d.sql.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM "+e.table+")").Scan(&found); err != nil {
			return err
		}
		if found {
			return ErrOccupied
		}
	}
	return nil
}

// Restore 仅向新建目录写入，经重开、凭据检查和原件核验后才切换位置。
func (d *DB) Restore(ctx context.Context, p *backup.Payload, admin Administrator) (result *DB, err error) {
	if err := d.Empty(ctx); err != nil {
		return nil, err
	}
	source, err := sql.Open("sqlite3", ":memory:?_foreign_keys=on")
	if err != nil {
		return nil, err
	}
	source.SetMaxOpenConns(1)
	defer source.Close()
	report, err := inspect(ctx, p, source)
	if err != nil {
		return nil, err
	}
	if _, err := source.ExecContext(ctx, "UPDATE account SET profile=?,salt=?,verifier=? WHERE id=?", admin.Profile, admin.Salt, admin.Verifier, report.Account); err != nil {
		return nil, err
	}
	target, err := d.writer.PrepareRestore(report.Archive)
	if errors.Is(err, os.ErrExist) {
		return nil, ErrOccupied
	}
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, target.Close()) }()
	return d.switchFolder(ctx, target, func(stage *DB) error { return stage.install(ctx, source, p) }, func(next *DB) error {
		account, err := next.Administrator(ctx)
		if err != nil || account == nil || account.ID != report.Account || account.ArchiveID != report.Archive ||
			account.Profile != admin.Profile || !bytes.Equal(account.Verifier, admin.Verifier) || !bytes.Equal(account.Salt, admin.Salt) {
			return ErrInvalid
		}
		return d.Empty(ctx)
	})
}

// 在切换前重开并核验，最后一步才原子替换配置。失败只清理本次创建的目标。
func (d *DB) switchFolder(ctx context.Context, target *location.Restoration, install, check func(*DB) error) (result *DB, err error) {
	// 暂停源队列。只有原子切换成功后才把工作交给新目录。
	// Drain the source worker and transfer it only after the configuration commits.
	if d.stopVideoJobs() {
		defer func() {
			if result == nil {
				d.StartVideoJobs()
			} else {
				result.StartVideoJobs()
			}
		}()
	}
	w, err := target.Acquire()
	if err != nil {
		return nil, err
	}
	stage, err := Open(ctx, w)
	if err != nil {
		return nil, err
	}
	if err := errors.Join(install(stage), stage.Close()); err != nil {
		return nil, err
	}
	w, err = target.Acquire()
	if err != nil {
		return nil, err
	}
	next, err := Open(ctx, w)
	if err != nil {
		return nil, err
	}
	defer func() {
		if result == nil {
			err = errors.Join(err, next.Close())
		}
	}()
	if err := next.verifyOriginals(ctx); err != nil {
		return nil, err
	}
	if err := check(next); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := target.Activate(d.writer, next.writer); err != nil {
		return nil, err
	}
	return next, nil
}

func (d *DB) install(ctx context.Context, source *sql.DB, p *backup.Payload) error {
	folder, err := d.writer.Folder()
	if err != nil {
		return err
	}
	var size uint64
	if err := source.QueryRowContext(ctx, "SELECT coalesce(sum(size),0) FROM blob").Scan(&size); err != nil {
		return err
	}
	if err := photo.CheckSpace(folder.Path, size); err != nil {
		return err
	}
	dir := filepath.Join(folder.Path, "originals")
	if err := os.Mkdir(dir, 0700); err != nil {
		return err
	}
	rows, err := source.QueryContext(ctx, "SELECT digest,format,size FROM blob")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := ctx.Err(); err != nil {
			return err
		}
		var o original
		if err := rows.Scan(&o.digest, &o.format, &o.size); err != nil {
			return err
		}
		if err := copyOriginal(p.Files[o.path()], filepath.Join(dir, o.digest), o.size); err != nil {
			return err
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return copyPages(ctx, source, d.sql)
}

func copyOriginal(src, dst string, size int64) error {
	input, err := os.Open(src)
	if err != nil {
		return err
	}
	defer input.Close()
	return writeOriginal(input, dst, size)
}

func writeOriginal(input io.Reader, dst string, size int64) error {
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	n, err := io.Copy(out, io.LimitReader(input, size+1))
	if n != size {
		err = errors.Join(err, ErrInvalid)
	}
	return errors.Join(err, out.Sync(), out.Close())
}

func (d *DB) verifyOriginals(ctx context.Context) error {
	folder, err := d.writer.Folder()
	if err != nil {
		return err
	}
	rows, err := d.sql.QueryContext(ctx, "SELECT digest,size FROM blob")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var digest string
		var size int64
		if err := rows.Scan(&digest, &size); err != nil {
			return err
		}
		f, err := photo.OpenOriginal(ctx, folder.Path, digest, size)
		if err != nil {
			return err
		}
		if err := f.Close(); err != nil {
			return err
		}
	}
	return rows.Err()
}
