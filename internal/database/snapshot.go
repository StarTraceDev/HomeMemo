// 一致性数据库快照。Consistent database snapshots.

package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/mattn/go-sqlite3"
)

// 使用 SQLite 在线备份获取含已提交 WAL 页的独立副本。失败时不开始迁移。
func snapshot(ctx context.Context, src *sql.DB, dir string, version int) (result error) {
	f, err := os.CreateTemp(dir, fmt.Sprintf("before-v%d-*.sqlite", version))
	if err != nil {
		return err
	}
	path := f.Name()
	defer func() {
		if result != nil {
			_ = os.Remove(path)
		}
	}()
	if err := f.Close(); err != nil {
		return err
	}
	dst, err := connect(path)
	if err != nil {
		return err
	}
	defer func() { result = errors.Join(result, dst.Close()) }()
	if err := copyPages(ctx, src, dst); err != nil {
		return err
	}
	var check string
	if err := dst.QueryRowContext(ctx, "PRAGMA quick_check").Scan(&check); err != nil {
		return err
	}
	if check != "ok" {
		return ErrInvalid
	}
	return nil
}

func copyPages(ctx context.Context, src, dst *sql.DB) error {
	from, err := src.Conn(ctx)
	if err != nil {
		return err
	}
	defer from.Close()
	to, err := dst.Conn(ctx)
	if err != nil {
		return err
	}
	defer to.Close()
	return from.Raw(func(s any) error {
		return to.Raw(func(d any) (result error) {
			backup, err := d.(*sqlite3.SQLiteConn).Backup("main", s.(*sqlite3.SQLiteConn), "main")
			if err != nil {
				return err
			}
			defer func() { result = errors.Join(result, backup.Finish()) }()
			for {
				if err := ctx.Err(); err != nil {
					return err
				}
				previous := backup.Remaining()
				done, err := backup.Step(256)
				if done || err != nil {
					return err
				}
				if previous == backup.Remaining() {
					// 驱动把 SQLITE_BUSY/LOCKED 返回为未完成，避免无限空转。
					select {
					case <-ctx.Done():
						return ctx.Err()
					case <-time.After(25 * time.Millisecond):
					}
				}
			}
		})
	})
}
